package t3codeoperator

//go:generate go tool controller-gen object paths=./api/...
//go:generate go tool controller-gen crd rbac:roleName=t3code-operator paths=./... output:crd:artifacts:config=deploy/crd output:rbac:artifacts:config=deploy/rbac
//go:generate go tool goimports -local github.com/tecnobrat/t3code-operator -w api/v1alpha1/zz_generated.deepcopy.go
