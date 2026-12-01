package v1alpha1

import (
	"encoding/json"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
)

func TestUnsetStorageIsOmitted(t *testing.T) {
	out, err := json.Marshal(T3Environment{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"storage"`) {
		t.Fatalf("unset storage must be omitted so the CRD default applies, got %s", out)
	}
}

func TestSetStorageIsSerialized(t *testing.T) {
	env := T3Environment{Spec: T3EnvironmentSpec{Storage: StorageSpec{Size: resource.MustParse("10Gi")}}}
	out, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"size":"10Gi"`) {
		t.Fatalf("set size must be serialized, got %s", out)
	}
}
