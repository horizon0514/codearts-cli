package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/horizon0514/codearts-cli/internal/client"
	"github.com/horizon0514/codearts-cli/internal/core"
)

func TestMergeMergeRequest(t *testing.T) {
	cli, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.URL.Path != "/v4/repositories/12345/merge-requests/7/merge" {
			t.Errorf("path = %s", r.URL.Path)
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body["squash"] != true || body["squash_commit_message"] != "feat: combined" || body["force_merge"] != true {
			t.Errorf("body = %v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"iid": 7, "state": "merged"})
	})
	defer srv.Close()

	resp, err := cli.MergeMergeRequest(context.Background(), 12345, 7, &client.MergeMRRequest{
		Squash:              true,
		SquashCommitMessage: "feat: combined",
		ForceMerge:          true,
	})
	if err != nil {
		t.Fatalf("MergeMergeRequest() error: %v", err)
	}
	if resp["state"] != "merged" {
		t.Errorf("response = %v", resp)
	}
}

func TestMergeMergeRequest_DefaultBody(t *testing.T) {
	cli, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if len(body) != 0 {
			t.Errorf("body = %v, want empty object", body)
		}
		w.Write([]byte(`{"state":"merged"}`))
	})
	defer srv.Close()

	if _, err := cli.MergeMergeRequest(context.Background(), 12345, 7, nil); err != nil {
		t.Fatalf("MergeMergeRequest() error: %v", err)
	}
}

func TestMergeMergeRequest_Validation(t *testing.T) {
	cli, err := client.New(&core.Config{AK: "TESTAK", SK: "TESTSK"})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	tests := []struct {
		name    string
		repoID  int
		iid     int
		req     *client.MergeMRRequest
		wantErr string
	}{
		{name: "repository ID", repoID: 0, iid: 7, wantErr: "repository_id"},
		{name: "merge request IID", repoID: 12345, iid: 0, wantErr: "merge_request_iid"},
		{name: "squash message", repoID: 12345, iid: 7, req: &client.MergeMRRequest{SquashCommitMessage: "message"}, wantErr: "requires squash"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := cli.MergeMergeRequest(context.Background(), tt.repoID, tt.iid, tt.req)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestUpdateMergeRequest(t *testing.T) {
	cli, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.URL.Path != "/v4/repositories/12345/merge-requests/7" {
			t.Errorf("path = %s", r.URL.Path)
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		want := map[string]interface{}{
			"title": "Revised title", "description": "", "state_event": "close",
			"force_remove_source_branch": false, "squash": true, "only_assignee_can_merge": false,
		}
		for key, value := range want {
			if body[key] != value {
				t.Errorf("body[%q] = %v, want %v", key, body[key], value)
			}
		}
		w.Write([]byte(`{"iid":7,"state":"closed"}`))
	})
	defer srv.Close()

	title, description, state := "Revised title", "", "close"
	removeSource, squash, onlyAssignee := false, true, false
	resp, err := cli.UpdateMergeRequest(context.Background(), 12345, 7, &client.UpdateMRRequest{
		Title: &title, Description: &description, StateEvent: &state,
		ForceRemoveSourceBranch: &removeSource, Squash: &squash, OnlyAssigneeCanMerge: &onlyAssignee,
	})
	if err != nil {
		t.Fatalf("UpdateMergeRequest() error: %v", err)
	}
	if resp["state"] != "closed" {
		t.Errorf("response = %v", resp)
	}
}

func TestUpdateMergeRequest_Validation(t *testing.T) {
	cli, err := client.New(&core.Config{AK: "TESTAK", SK: "TESTSK"})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if _, err := cli.UpdateMergeRequest(context.Background(), 0, 7, &client.UpdateMRRequest{}); err == nil {
		t.Error("expected repository ID validation error")
	}
	if _, err := cli.UpdateMergeRequest(context.Background(), 12345, 0, &client.UpdateMRRequest{}); err == nil {
		t.Error("expected merge request IID validation error")
	}
	if _, err := cli.UpdateMergeRequest(context.Background(), 12345, 7, nil); err == nil {
		t.Error("expected request body validation error")
	}
}
