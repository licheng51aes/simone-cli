package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTaskListHydratesExpandedRowsInBatches(t *testing.T) {
	stubs := make([]string, 51)
	childIDs := make([]string, len(stubs))
	for i := range stubs {
		childIDs[i] = fmt.Sprintf("child-%02d", i)
		stubs[i] = fmt.Sprintf(`{"id":%q,"parentId":"group","loading":true}`, childIDs[i])
	}
	var batches atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "test-session" || r.Header.Get("projectId") != "default" {
			t.Errorf("missing authentication on %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/api-task/tasks":
			query := r.URL.Query()
			want := url.Values{
				"page": {"0"}, "pageSize": {"8"}, "finished": {"false"}, "own": {"true"},
				"type": {"worldsim,logsim,logreplay"}, "expandedIds": {"group"}, "searchFilter": {"rain & fog"},
			}
			if r.Method != http.MethodGet || !reflect.DeepEqual(query, want) {
				t.Errorf("task list received %v; want %v", query, want)
			}
			_, _ = fmt.Fprintf(w, `{"code":0,"data":{"page":0,"pageSize":8,"total":3,"list":[
				{"id":"group","parentId":null,"name":"Rain run","type":"logsim","userId":"creator","state":"pending",
				 "hasFinished":false,"finishNumber":"0","passNumber":0,"totalNumber":"52",
				 "testPlanId":"plan-1","testPlan":{"name":"Rain plan","data":{"type":"regression"}}},
				%s,
				{"id":"direct","parentId":"group","caseId":"case-world","type":"worldsim","key":"started",
				 "case":{"name":"World case","vehicles":[{"id":"v-snapshot","name":"Original model","instanceId":"Ego"}]},
				 "vehicleId":"v-override"}
			]}}`, strings.Join(stubs, ","))
		case "/api-task/tasks/task":
			ids := strings.Split(r.URL.Query().Get("taskIds"), ",")
			switch batches.Add(1) {
			case 1:
				if !reflect.DeepEqual(ids, childIDs[:50]) {
					t.Errorf("unexpected first task detail batch: %v", ids)
				}
				var details []string
				for _, id := range ids {
					if id == childIDs[0] {
						details = append(details, fmt.Sprintf(`{"id":%q,"parentId":"-1","loading":false,"caseId":"case-1",
							"case":{"name":"Wet road","tags":["rain"],"vehicles":[]},"key":"ended","type":"logsim","pass":false,
							"createAt":"2024-01-01T00:00:00Z","createTime":"1704067200000","updateTime":1704067210000,
							"record":{"duration":2.5,"routes":{"private":{}}},"evaluationReportStatus":"ended",
							"controller":[{"id":"ctrl-1","algorithmId":"algo","name":"Planner","versionId":"version",
							"vehicleInstanceId":"Ego","vehicleId":"v-log","vehicleName":"Stored model","params":{"private":true}}]}`, id))
					} else {
						details = append(details, fmt.Sprintf(`{"id":%q,"parentId":"-1","caseName":"Task case","key":"ended"}`, id))
					}
				}
				// Return a different order than the list to check ID-based hydration.
				for left, right := 0, len(details)-1; left < right; left, right = left+1, right-1 {
					details[left], details[right] = details[right], details[left]
				}
				_, _ = fmt.Fprintf(w, `{"code":0,"data":{"tasks":[%s]}}`, strings.Join(details, ","))
			case 2:
				if !reflect.DeepEqual(ids, childIDs[50:]) {
					t.Errorf("unexpected second task detail batch: %v", ids)
				}
				_, _ = fmt.Fprint(w, `{"code":0,"data":{"tasks":[]}}`)
			default:
				t.Error("unexpected extra task detail lookup")
				w.WriteHeader(http.StatusBadRequest)
			}
		case "/api-user/users/getUsers":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"users":{"creator":"Rain Tester"}}}`)
		case "/api-task/configs":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"testTypes":[{"id":"regression","name":"回归测试"}]}}`)
		case "/api-task/sessions/queue":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"queue":{"group":0,"other":3}}}`)
		case "/api-asset/vehicles/vehicles":
			assertTestListVehicleLookup(t, r, []string{"v-log", "v-override"})
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"vehicles":[{"id":"v-log","name":"Live log model"},{"id":"v-override","name":"Live override"}]}}`)
		default:
			t.Errorf("unexpected list request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	args := []string{"test", "task", "list"}
	cli, stdout, stderr := jsonTestCommand(t, "", append(args, "--page", "0", "--pageSize", "8",
		"--expandedIds", "group", "--searchFilter", "rain & fog")...)
	if err := cli.Execute(); err != nil || stderr.Len() != 0 {
		t.Fatalf("task list failed: %v, stderr: %q", err, stderr)
	}
	assertDocumentedCommandOutput(t, stdout.Bytes(), args...)
	page := readTestListPage(t, stdout.Bytes())
	if len(page.List) != 53 || page.Page != 0 || page.PageSize != 8 || page.Total != 3 || batches.Load() != 2 {
		t.Fatalf("unexpected page or batch count: %d rows, page %d, size %d, total %d, %d batches",
			len(page.List), page.Page, page.PageSize, page.Total, batches.Load())
	}
	assertTestListRow(t, page.List[0], `{"id":"group","parentId":null,"name":"Rain run","type":"logsim",
		"userId":"creator","userName":"Rain Tester","state":"pending","hasFinished":false,"queuePosition":0,
		"finishNumber":0,"passNumber":0,"totalNumber":52,"passRate":0,
		"testPlanId":"plan-1","testPlanName":"Rain plan","testType":"regression","testTypeName":"回归测试"}`)
	assertTestListRow(t, page.List[1], `{"id":"child-00","parentId":"group","caseId":"case-1","name":"Wet road",
		"type":"logsim","state":"ended","pass":false,"created":1704067200000,"startTime":1704067200000,
		"endTime":1704067202500,"duration":2500,"tags":["rain"],"evaluationReportStatus":"ended",
		"vehicles":[{"id":"v-log","name":"Live log model","instanceId":"Ego"}],
		"algorithms":[{"id":"algo","name":"Planner","versionId":"version","vehicleInstanceId":"Ego","controllerId":"ctrl-1"}]}`)
	for i, id := range childIDs {
		if page.List[i+1]["id"] != id || page.List[i+1]["parentId"] != "group" {
			t.Fatalf("row %d is out of order or has the wrong parent: %v", i+1, page.List[i+1])
		}
	}
	assertTestListRow(t, page.List[51], `{"id":"child-50","parentId":"group","loading":true}`)
	assertTestListRow(t, page.List[52], `{"id":"direct","parentId":"group","caseId":"case-world","name":"World case","type":"worldsim",
		"state":"started","vehicles":[{"id":"v-override","name":"Live override","instanceId":"Ego"}]}`)
}

func TestPlanListResolvesNamesAndPreservesFilters(t *testing.T) {
	const options = `{"search":"湿滑 50% & a+b /%2F","categoryList":["worldsim","logsim","logreplay"]}`
	var linkedLookups atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api-task/testPlan":
			query := r.URL.Query()
			decoded, err := url.PathUnescape(query.Get("options"))
			if r.Method != http.MethodGet || query.Get("page") != "2" || query.Get("pageSize") != "5" ||
				err != nil || decoded != options {
				t.Errorf("plan list lost pagination or options: %v, decoded %q (%v)", query, decoded, err)
			}
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"total":8,"list":[
				{"id":"p1","name":"Weekly","type":"r","category":"worldsim","userId":"u1",
				 "categoryIds":["child-dir","missing-dir"],"caseSuiteIds":["suite"],
				 "vehicleConfig":{"Ego":{"id":"v1","name":"Former ego","algorithms":[{"id":"slot","name":"Not the algorithm name","algorithmId":"algo-1","algorithmVId":"v3","version":"3"}]}},
				 "triggerType":"timed","trigger":{"type":"weekly","day":0,"at":"08:00"},
				 "notification":{"type":"dingtalk","condition":"failed","groupId":"chat","groupName":"QA group","token":"not-a-column"},
				 "createAt":"2024-01-01T00:00:00Z"},
				{"id":"p2","name":"Legacy","category":"logsim","userId":"unknown","triggerType":"conditional",
				 "trigger":{"testplanId":"external","condition":"any"},
				 "algorithm":{"id":"algo-2","name":"Stored algorithm","vId":"legacy","version":"2"},
				 "notification":{"type":"none","condition":"passed"}},
				{"id":"p3","name":"Replay","category":"logreplay","triggerType":"conditional",
				 "trigger":{"testplanId":"external","condition":"passed"},
				 "vehicleConfig":{"Ego":{"id":"ignored","algorithms":[{"algorithmId":"ignored"}]}}},
				{"id":"p4","name":"Linked","triggerType":"conditional","trigger":{"testplanId":"p1","condition":"failed"}}
			]}}`)
		case "/api-user/users/getUsers":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"users":{"u1":"Plan author"}}}`)
		case "/api-task/configs":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"testTypes":[{"id":"r","name":"回归测试"}]}}`)
		case "/api-asset/vehicles/vehicles":
			assertTestListVehicleLookup(t, r, []string{"v1"})
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"vehicles":[{"id":"v1","name":"Current ego"}]}}`)
		case "/api-asset/algorithms/list":
			if r.Method != http.MethodGet || r.URL.Query().Get("ids") != "algo-1,algo-2" {
				t.Errorf("unexpected algorithm lookup: %s %s", r.Method, r.URL)
			}
			_, _ = fmt.Fprint(w, `{"code":0,"data":[{"id":"algo-1","name":"Current planner"}]}`)
		case "/api-case/categories":
			query := r.URL.Query()
			if query.Get("withCases") != "false" || query.Get("owner") != "project" || query.Get("type") != "openscenario" {
				t.Errorf("expected project case directories, got %v", query)
			}
			_, _ = fmt.Fprint(w, `{"success":true,"data":{"categories":[{"id":"parent","parentId":"projectCategory","name":"Weather"},{"id":"child-dir","parentId":"parent","name":"Rain"}]}}`)
		case "/api-asset/suites":
			if r.URL.Query().Get("isProjectItem") != "true" {
				t.Error("expected project case suites")
			}
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"allIds":["suite"],"byId":{"suite":{"id":"suite","parentId":null,"name":"Smoke suite"}}}}`)
		case "/api-task/testPlan/external":
			linkedLookups.Add(1)
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"id":"external","name":"Prerequisite","vehicleConfig":{"private":{}}}}`)
		default:
			t.Errorf("unexpected list request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	args := []string{"test", "plan", "list"}
	cli, stdout, stderr := jsonTestCommand(t, "", append(args, "--page", "2", "--pageSize", "5", "--options", options)...)
	if err := cli.Execute(); err != nil || stderr.Len() != 0 {
		t.Fatalf("plan list failed: %v, stderr: %q", err, stderr)
	}
	assertDocumentedCommandOutput(t, stdout.Bytes(), args...)
	page := readTestListPage(t, stdout.Bytes())
	if len(page.List) != 4 || page.Page != 2 || page.PageSize != 5 || page.Total != 8 || linkedLookups.Load() != 1 {
		t.Fatalf("unexpected plan pagination or prerequisite lookups: %+v, %d lookups", page, linkedLookups.Load())
	}
	assertTestListRow(t, page.List[0], `{"id":"p1","name":"Weekly","type":"r","typeName":"回归测试","category":"worldsim",
		"categories":[{"id":"child-dir","name":"Rain","path":"用例分组/Weather/Rain"},{"id":"missing-dir"}],
		"caseSuites":[{"id":"suite","name":"Smoke suite","path":"用例集分组/Smoke suite"}],
		"vehicles":[{"id":"v1","name":"Current ego","instanceId":"Ego"}],
		"algorithms":[{"id":"algo-1","name":"Current planner","versionId":"v3","version":"3","vehicleInstanceId":"Ego"}],
		"userId":"u1","userName":"Plan author","created":1704067200000,"triggerType":"timed",
		"trigger":{"type":"weekly","day":0,"at":"08:00"},"notification":{"type":"dingtalk","condition":"failed","groupId":"chat","groupName":"QA group"}}`)
	assertTestListRow(t, page.List[1], `{"id":"p2","name":"Legacy","category":"logsim","userId":"unknown",
		"categories":[],"caseSuites":[],"vehicles":[],"algorithms":[{"id":"algo-2","name":"Stored algorithm","versionId":"legacy","version":"2"}],
		"triggerType":"conditional","trigger":{"testPlanId":"external","testPlanName":"Prerequisite","condition":"any"},"notification":{"type":"none"}}`)
	assertTestListRow(t, page.List[2], `{"id":"p3","name":"Replay","category":"logreplay","categories":[],"caseSuites":[],
		"vehicles":[],"algorithms":[],"triggerType":"conditional","trigger":{"testPlanId":"external","testPlanName":"Prerequisite","condition":"passed"}}`)
	assertTestListRow(t, page.List[3], `{"id":"p4","name":"Linked","categories":[],"caseSuites":[],"vehicles":[],"algorithms":[],
		"triggerType":"conditional","trigger":{"testPlanId":"p1","testPlanName":"Weekly","condition":"failed"}}`)
}

func TestTestManagementListsHandleEmptyPages(t *testing.T) {
	const filter = `{"search":"10% + 20%"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api-task/tasks":
			query := r.URL.Query()
			if query.Get("page") != "0" || query.Get("pageSize") != "12" || query.Get("finished") != "true" ||
				query.Get("own") != "false" || query.Get("type") != "logreplay" {
				t.Errorf("incorrect task defaults or filters: %v", query)
			}
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"page":0,"pageSize":12,"total":0,"list":[]}}`)
		case "/api-task/testPlan":
			query := r.URL.Query()
			options, err := url.PathUnescape(query.Get("options"))
			if query.Get("page") != "1" || query.Get("pageSize") != "20" || err != nil || options != filter {
				t.Errorf("incorrect plan defaults or double-encoded filter: %v (%v)", query, err)
			}
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"total":0,"list":[]}}`)
		default:
			t.Errorf("empty list should not enrich rows: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	for _, args := range [][]string{
		{"test", "task", "list", "--finished", "true", "--own", "false", "--type", "logreplay"},
		{"test", "plan", "list", "--options", url.PathEscape(filter)},
	} {
		cli, stdout, stderr := jsonTestCommand(t, "", args...)
		if err := cli.Execute(); err != nil || !strings.Contains(stderr.String(), "Using default pagination") {
			t.Fatalf("%v failed: %v, stdout: %q, stderr: %q", args, err, stdout, stderr)
		}
		page := readTestListPage(t, stdout.Bytes())
		if page.List == nil || len(page.List) != 0 || page.Total != 0 {
			t.Fatalf("expected a non-null empty list: %s", stdout)
		}
		assertDocumentedCommandOutput(t, stdout.Bytes(), args[:3]...)
	}
}

func TestTestManagementListsReportInvalidResponses(t *testing.T) {
	for _, test := range []struct {
		name, group, upstream, wantError string
	}{
		{"task base row", "task", `{"page":0,"pageSize":12,"total":1,"list":[{"id":"no-parent"}]}`, "parentId"},
		{"task malformed details", "task", `{"page":0,"pageSize":12,"total":1,"list":[{"id":"child","parentId":"group","loading":true}]}`, "missing tasks"},
		{"plan malformed base", "plan", `{"total":1}`, "valid list and total"},
		{"plan lookup failure", "plan", `{"total":1,"list":[{"id":"p","name":"Plan","userId":"creator"}]}`, "HTTP 503"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api-task/tasks", "/api-task/testPlan":
					_, _ = fmt.Fprintf(w, `{"code":0,"data":%s}`, test.upstream)
				case "/api-task/tasks/task":
					_, _ = fmt.Fprint(w, `{"code":0,"data":{"tasks":null}}`)
				case "/api-user/users/getUsers":
					w.WriteHeader(http.StatusServiceUnavailable)
				default:
					t.Errorf("unexpected request: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			cli, stdout, _ := jsonTestCommand(t, "", "test", test.group, "list")
			err := cli.Execute()
			output := stdout.String()
			if err == nil || !strings.Contains(err.Error(), test.wantError) || (output != "" && !strings.HasPrefix(output, "Usage:\n")) {
				t.Fatalf("expected %q without successful output, got %v, stdout: %q", test.wantError, err, stdout)
			}
		})
	}
}

func assertTestListVehicleLookup(t *testing.T, r *http.Request, ids []string) {
	t.Helper()
	var body struct {
		IDs  []string `json:"ids"`
		Crop bool     `json:"crop"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); r.Method != http.MethodPost || err != nil ||
		!body.Crop || !reflect.DeepEqual(body.IDs, ids) {
		t.Errorf("incorrect vehicle lookup: %s %+v, %v", r.Method, body, err)
	}
}

type testManagementPage struct {
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Total    int              `json:"total"`
	List     []map[string]any `json:"list"`
}

func readTestListPage(t *testing.T, payload []byte) testManagementPage {
	t.Helper()
	var response struct {
		Data testManagementPage `json:"data"`
	}
	if err := json.Unmarshal(payload, &response); err != nil {
		t.Fatal(err)
	}
	return response.Data
}

func assertTestListRow(t *testing.T, row map[string]any, expected string) {
	t.Helper()
	var want map[string]any
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(row, want) {
		got, _ := json.Marshal(row)
		t.Errorf("row = %s; want %s", got, expected)
	}
}
