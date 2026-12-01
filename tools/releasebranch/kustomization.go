package main

const (
	componentAPIVersion = "kustomize.config.k8s.io/v1alpha1"
	componentKind       = "Component"
)

// kustomization is the subset of the kustomize component schema that the
// release branch writes.
type kustomization struct {
	APIVersion string           `json:"apiVersion"`
	Kind       string           `json:"kind"`
	Images     []kustomizeImage `json:"images,omitempty"`
}

type kustomizeImage struct {
	Name   string `json:"name"`
	NewTag string `json:"newTag,omitempty"`
}
