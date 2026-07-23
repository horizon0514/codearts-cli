package cmd_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/horizon0514/codearts-cli/cmd"
)

// tree mirrors a modules/tree response:
//
//	数据平台
//	  ├─ 数据管理
//	  └─ 工作流
//	算法平台
//	  └─ 数据管理   (duplicate leaf name → ambiguous)
func tree() map[string]interface{} {
	node := func(id, name string, children ...interface{}) map[string]interface{} {
		return map[string]interface{}{"id": id, "display_value": name, "child_modules": children}
	}
	return map[string]interface{}{
		"result": map[string]interface{}{
			"modules": []interface{}{
				node("1", "数据平台",
					node("11", "数据管理"),
					node("12", "工作流"),
				),
				node("2", "算法平台",
					node("21", "数据管理"),
				),
			},
		},
	}
}

func TestResolveModuleIDs_UniqueLeaf(t *testing.T) {
	got, err := cmd.ResolveModuleIDs(tree(), "工作流")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"12"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestResolveModuleIDs_Subtree(t *testing.T) {
	// 数据平台 has children 数据管理(11) and 工作流(12): matching the parent
	// must return the parent id plus every descendant id.
	got, err := cmd.ResolveModuleIDs(tree(), "数据平台")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"1", "11", "12"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestResolveModuleIDs_Ambiguous(t *testing.T) {
	_, err := cmd.ResolveModuleIDs(tree(), "数据管理")
	if err == nil {
		t.Fatal("expected ambiguity error")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("error = %s", err)
	}
}

func TestResolveModuleIDs_DisambiguateByPath(t *testing.T) {
	got, err := cmd.ResolveModuleIDs(tree(), "算法平台/数据管理")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"21"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestResolveModuleIDs_NotFound(t *testing.T) {
	_, err := cmd.ResolveModuleIDs(tree(), "不存在")
	if err == nil {
		t.Fatal("expected not-found error")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error = %s", err)
	}
}
