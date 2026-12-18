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

func TestSceneResourceListsJoinBatchSyncStatus(t *testing.T) {
	tests := []struct {
		group, endpoint, path, result, syncResult, want string
		flags                                           []string
		query                                           url.Values
	}{
		{
			group: "static-scene", endpoint: "/api-scene/scene-assets", path: "3dgs/scene-1/",
			query:      url.Values{"page": {"1"}, "pageSize": {"20"}, "status": {"available"}},
			result:     `{"page":1,"pageSize":20,"total":4,"list":[{"id":"scene-1","name":"Warehouse","assetType":"3dgs","format":"ply","status":"available","psnr":0,"tags":null,"trainParams":{"internal":true}}]}`,
			syncResult: `{"code":0,"data":[{"path":"3dgs/scene-1/","isRunning":false,"percentage":"100%","verified":true}]}`,
			want:       `{"code":0,"data":{"page":1,"pageSize":20,"total":4,"list":[{"id":"scene-1","name":"Warehouse","assetType":"3dgs","format":"ply","status":"available","psnr":0,"sync":{"path":"3dgs/scene-1/","status":"synced","percentage":100}}]}}`,
		},
		{
			group: "model", endpoint: "/api-scene/model-assets", path: "assets/9007199254740993/",
			flags:      []string{"--page", "2", "--pageSize", "3", "--status", `["available","unavailable"]`, "--type", `["Car"]`},
			query:      url.Values{"page": {"2"}, "pageSize": {"3"}, "status": {"available", "unavailable"}, "type": {"Car"}},
			result:     `{"code":0,"data":{"page":2,"pageSize":3,"total":7,"list":[{"id":9007199254740993,"name":"Car model","status":"unavailable","type":"Car","geometrySize":{"length":4.2,"unit":"m","internal":true},"fileCollection":"internal"}]}}`,
			syncResult: `{"code":0,"data":[{"path":"assets/9007199254740993/","isRunning":false,"percentage":"queued"}]}`,
			want:       `{"code":0,"data":{"page":2,"pageSize":3,"total":7,"list":[{"id":"9007199254740993","name":"Car model","status":"unavailable","type":"Car","geometrySize":{"length":4.2,"unit":"m"},"sync":{"path":"assets/9007199254740993/","status":"waiting","percentage":0}}]}}`,
		},
		{
			group: "replay", endpoint: "/api-scene/replay-assets", path: "replay/mcap/replay-1/",
			flags:      []string{"--format", `["mcap","ros2"]`},
			query:      url.Values{"page": {"1"}, "pageSize": {"20"}, "format": {"mcap", "ros2"}},
			result:     `{"code":0,"data":{"page":1,"pageSize":20,"total":1,"list":[{"id":"replay-1","name":"Drive recording","format":"mcap","fileSize":800,"folderSize":1000,"rawDataName":"Drive","fileUrl":"internal"}]}}`,
			syncResult: `{"code":0,"data":[{"path":"replay/mcap/replay-1/","isRunning":false,"percentage":"100%","verified":false,"verifyError":"checksum mismatch"}]}`,
			want:       `{"code":0,"data":{"page":1,"pageSize":20,"total":1,"list":[{"id":"replay-1","name":"Drive recording","format":"mcap","fileSize":800,"folderSize":1000,"rawDataName":"Drive","sync":{"path":"replay/mcap/replay-1/","status":"failed","percentage":100,"failureReason":"checksum mismatch"}}]}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.group, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				assertResourceAuth(t, req)
				switch req.URL.Path {
				case tt.endpoint:
					if req.Method != http.MethodGet || !reflect.DeepEqual(req.URL.Query(), tt.query) {
						t.Errorf("list request = %s %s; want GET with %v", req.Method, req.URL, tt.query)
					}
					_, _ = fmt.Fprint(w, tt.result)
				case "/api-task/rclone/status/batch":
					assertResourceBatchBody(t, req, "paths", tt.path)
					_, _ = fmt.Fprint(w, tt.syncResult)
				default:
					t.Errorf("unexpected request: %s %s", req.Method, req.URL)
					http.NotFound(w, req)
				}
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			assertResourceOutput(t, tt.want, append([]string{"asset", tt.group, "list"}, tt.flags...)...)
		})
	}
}

func TestMapResourceSearchJoinsScenesAndKeepsSyncSeparate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		assertResourceAuth(t, req)
		switch req.URL.Path {
		case "/api-case/maps/search":
			want := url.Values{"page": {"1"}, "pageSize": {"20"}, "categories": {"customized"}, "sceneAssetId": {"s-1"}}
			if req.Method != http.MethodGet || !reflect.DeepEqual(req.URL.Query(), want) {
				t.Errorf("map search = %s %s; want GET with %v", req.Method, req.URL, want)
			}
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"page":1,"total":2,"maps":[
				{"id":"map-1","name":"Main map","mapType":"xodr","category":"customized","userId":"creator","data":{"sceneAssetId":"s-1","tags":["tag-1"],"size":42,"notes":"test","proj":{"geoReference":{"localEnuExt":"+proj=tmerc"}}}},
				{"id":"map-2","name":"Exit map","data":{"sceneAssetId":"s-1"}}]}}`)
		case "/api-scene/scene-assets/batch-query":
			assertResourceBatchBody(t, req, "ids", "s-1")
			if req.Header.Get("language") != "zh-Hans" {
				t.Error("linked scene lookup lost the requested language")
			}
			_, _ = fmt.Fprint(w, `{"list":[{"id":"s-1","name":"Static site","assetType":"3dgs","status":"available"}]}`)
		case "/api-task/rclone/status/batch":
			assertResourceBatchBody(t, req, "paths", "maps/map-1/", "maps/map-2/")
			_, _ = fmt.Fprint(w, `{"code":0,"data":[
				{"path":"maps/map-2/","isRunning":true,"percentage":"35.5%"},
				{"path":"maps/map-1/","isRunning":false,"percentage":"100%"}]}`)
		default:
			t.Errorf("unexpected request: %s %s", req.Method, req.URL)
			http.NotFound(w, req)
		}
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
	assertResourceOutput(t, `{"code":0,"data":{"page":1,"total":2,"maps":[
		{"id":"map-1","name":"Main map","mapType":"xodr","category":"customized","creatorId":"creator","builtIn":false,"tags":["tag-1"],"fileSize":42,"remark":"test","coordinateTransform":"+proj=tmerc","thumbnailUrl":"/api-case/maps/thumbnails/map-1.png","sceneAssetId":"s-1","sceneAssetName":"Static site","sceneAssetType":"3dgs","sceneAssetStatus":"available","sync":{"path":"maps/map-1/","status":"verifying","percentage":100}},
		{"id":"map-2","name":"Exit map","builtIn":false,"thumbnailUrl":"/api-case/maps/thumbnails/map-2.png","sceneAssetId":"s-1","sceneAssetName":"Static site","sceneAssetType":"3dgs","sceneAssetStatus":"available","sync":{"path":"maps/map-2/","status":"syncing","percentage":35.5}}]}}`,
		"asset", "map", "search", "--sceneAssetId", "s-1", "--language", "zh-Hans")
}

func TestSceneResourceStatusLookupPreservesEmptyAndReportsErrors(t *testing.T) {
	for _, tt := range []struct {
		name, rows, status, errorText string
	}{
		{name: "empty page", rows: `[]`},
		{name: "missing linked status", rows: `[{"id":"s-1","name":"Site","assetType":"3dgs"}]`,
			status: `{"code":0,"data":[]}`, errorText: "sync status response is missing"},
		{name: "batch request failed", rows: `[{"id":"s-1","name":"Site","assetType":"3dgs"}]`,
			status: `{"code":1}`, errorText: "query scene asset sync status"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch req.URL.Path {
				case "/api-scene/scene-assets":
					_, _ = fmt.Fprintf(w, `{"page":1,"pageSize":20,"total":0,"list":%s}`, tt.rows)
				case "/api-task/rclone/status/batch":
					if tt.status == "" {
						t.Error("empty asset page must not query sync status")
					}
					_, _ = fmt.Fprint(w, tt.status)
				default:
					t.Errorf("unexpected request: %s %s", req.Method, req.URL)
					http.NotFound(w, req)
				}
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			args := []string{"asset", "static-scene", "list"}
			if tt.errorText == "" {
				assertResourceOutput(t, `{"code":0,"data":{"page":1,"pageSize":20,"total":0,"list":[]}}`, args...)
				return
			}
			cli, stdout, _ := jsonTestCommand(t, "", args...)
			if err := cli.Execute(); err == nil || !strings.Contains(err.Error(), tt.errorText) || json.Valid(stdout.Bytes()) {
				t.Fatalf("expected a sync error without asset output, got %v and %q", err, stdout)
			}
		})
	}
}

func TestSceneResourceListChunksSyncStatus(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/api-scene/model-assets":
			rows := make([]map[string]string, 101)
			for i := range rows {
				id := fmt.Sprintf("model-%d", i+1)
				rows[i] = map[string]string{"id": id, "name": id}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"page": 1, "pageSize": 101, "total": 101, "list": rows})
		case "/api-task/rclone/status/batch":
			var body struct{ Paths []string }
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Error(err)
				return
			}
			n := len(body.Paths)
			if n == 0 || n > 100 {
				t.Errorf("sync batch sent %d paths", n)
			}
			calls.Add(1)
			rows := make([]map[string]any, 0, n)
			for _, path := range body.Paths {
				rows = append(rows, map[string]any{"path": path, "percentage": "0%", "isRunning": false})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": rows})
		default:
			t.Errorf("unexpected request: %s %s", req.Method, req.URL)
			http.NotFound(w, req)
		}
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
	cli, stdout, _ := jsonTestCommand(t, "", "asset", "model", "list", "--page", "1", "--pageSize", "101")
	if err := cli.Execute(); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Data struct {
			List []struct {
				Sync struct {
					Path, Status string
				}
			}
		}
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if rows := result.Data.List; calls.Load() != 2 || len(rows) != 101 ||
		rows[100].Sync.Path != "assets/model-101/" || rows[100].Sync.Status != "not_synced" {
		t.Fatalf("batching lost status results: %d calls, %d rows", calls.Load(), len(rows))
	}
}

func TestVehicleResourceListsProjectAndPageLocally(t *testing.T) {
	for _, tt := range []struct {
		group, schema, result, want string
		flags                       []string
	}{
		{
			group: "vehicle-model", schema: "vehicleModel",
			flags:  []string{"--page", "2", "--pageSize", "1", "--keyword", "  CoUPE  ", "--keywordField", "name", "--language", "zh-Hans"},
			result: `{"code":0,"data":{"vehicleModel":[{"id":"custom","name":"Sport Coupe","category":"PassengerCar","createTime":2,"updateTime":30,"dynamicsId":"srvehicles","dimensions":{"length":4.7,"offset":8},"root":"/assets/coupe/","thumbnail":"thumb.png","parts":["internal"]},{"id":"built","name":"City Coupe","builtIn":true,"updateTime":10},{"id":"other","name":"Sport Truck","builtIn":true}]}}`,
			want:   `{"code":0,"data":{"page":2,"pageSize":1,"total":2,"vehicleModel":[{"id":"custom","name":"Sport Coupe","builtIn":false,"category":"PassengerCar","createTime":2,"updateTime":30,"dynamicsId":"srvehicles","vehicleType":"Car","dimensions":{"length":4.7},"thumbnail":"/assets/coupe/thumb.png"}]}}`,
		},
		{
			group: "sensor", schema: "sensor", flags: []string{"--category", "camera"},
			result: `{"code":0,"data":{"sensor":[{"id":"front","name":"Front camera","category":"camera","classId":"frontCamera","builtIn":true,"createUserId":"maker","params":{"vendor":"vendor","frequency":30,"resolutionWidth":"1920","resolutionHeight":1080,"horizontalFOV":90,"paramsDesc":"Preset notes","unlisted":"internal"}},{"id":"scan","name":"Lidar","category":"lidar"}]}}`,
			want:   `{"code":0,"data":{"page":1,"pageSize":10,"total":1,"sensor":[{"id":"front","name":"Front camera","category":"camera","classId":"frontCamera","builtIn":true,"creatorId":"maker","vendor":"vendor","frequency":30,"resolution":{"width":1920,"height":1080},"horizontalFOV":90,"notes":"Preset notes"}]}}`,
		},
		{
			group: "dynamics", schema: "dynamics",
			result: `{"code":0,"data":{"dynamics":[{"id":"truck","name":"Truck preset","type":"srvehicle-truck","updateTime":5,"params":{"Transmission":{"PowertrainModel":"Hybrid"},"internal":true}},{"id":"car","name":"Passenger car","type":"srvehicles","createTime":8,"params":{"VehicleType":"Car","Transmission":{"PowertrainModel":"Electric"}}}]}}`,
			want:   `{"code":0,"data":{"page":1,"pageSize":10,"total":2,"dynamics":[{"id":"car","name":"Passenger car","type":"srvehicles","vehicleType":"Car","createTime":8,"powertrain":"Electric","builtIn":false},{"id":"truck","name":"Truck preset","type":"srvehicle-truck","vehicleType":"Truck","updateTime":5,"powertrain":"Hybrid","builtIn":false}]}}`,
		},
		{
			group: "sensor", schema: "sensor", flags: []string{"--page", "9223372036854775807", "--pageSize", "2"},
			result: `{"code":0,"data":{"sensor":[{"id":"fusion","name":"Hidden fusion","category":"perfectsensorFusion"},{"id":"camera","name":"Camera","category":"camera"}]}}`,
			want:   `{"code":0,"data":{"page":9223372036854775807,"pageSize":2,"total":1,"sensor":[]}}`,
		},
		{
			group: "vehicle-model", schema: "vehicleModel",
			result: `{"code":0,"data":{}}`,
			want:   `{"code":0,"data":{"page":1,"pageSize":10,"total":0,"vehicleModel":[]}}`,
		},
	} {
		t.Run(tt.group, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				assertResourceAuth(t, req)
				want := url.Values{"schema": {tt.schema}}
				if tt.schema != "vehicleModel" {
					want.Set("vehicleOnly", "true")
				}
				if req.Method != http.MethodGet || req.URL.Path != "/api-asset/assets" || !reflect.DeepEqual(req.URL.Query(), want) {
					t.Errorf("vehicle resource list sent the wrong request: %s %s; want GET /api-asset/assets %v", req.Method, req.URL, want)
				}
				_, _ = fmt.Fprint(w, tt.result)
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			assertResourceOutput(t, tt.want, append([]string{"asset", tt.group, "list"}, tt.flags...)...)
		})
	}
}

func TestGenericMapListStillUsesLegacyEndpoint(t *testing.T) {
	const response = `{"code":0,"data":{"page":1,"total":1,"maps":[{"id":"m-1","data":{"id":"m-1","name":"Original"}}]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/api-case/maps" {
			t.Errorf("generic map list was redirected: %s %s", req.Method, req.URL)
		}
		_, _ = fmt.Fprint(w, response)
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
	cli, stdout, _ := jsonTestCommand(t, "", "asset", "map", "list")
	if err := cli.Execute(); err != nil || stdout.String() != response+"\n" {
		t.Fatalf("generic map list changed: %v, stdout: %q", err, stdout)
	}
}

func assertResourceAuth(t *testing.T, req *http.Request) {
	t.Helper()
	if req.Header.Get("Authorization") != "test-session" || req.Header.Get("projectId") != "default" {
		t.Errorf("resource request to %s is missing the active project session", req.URL.Path)
	}
}

func assertResourceBatchBody(t *testing.T, req *http.Request, key string, want ...string) {
	t.Helper()
	var body map[string][]string
	if err := json.NewDecoder(req.Body).Decode(&body); req.Method != http.MethodPost || err != nil || len(body) != 1 || !reflect.DeepEqual(body[key], want) {
		t.Errorf("batch request = %s %v (%v); want POST with %s=%v", req.Method, body, err, key, want)
	}
}

func assertResourceOutput(t *testing.T, wantJSON string, args ...string) {
	t.Helper()
	cli, stdout, stderr := jsonTestCommand(t, "", args...)
	if err := cli.Execute(); err != nil {
		t.Fatalf("%v failed: %v, stderr: %q", args, err, stderr)
	}
	var got, want any
	wantDecoder := json.NewDecoder(strings.NewReader(wantJSON))
	wantDecoder.UseNumber()
	if err := wantDecoder.Decode(&want); err != nil {
		t.Fatal(err)
	}
	gotDecoder := json.NewDecoder(stdout)
	gotDecoder.UseNumber()
	if err := gotDecoder.Decode(&got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v output = %v (%v); want %s", args, got, err, wantJSON)
	}
	output, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	assertDocumentedCommandOutput(t, output, args[:3]...)
}
