package runner

import (
	"errors"
	"fmt"

	log "github.com/sirupsen/logrus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	ownerLabelKey   = "CreatedBy"
	ownerLabelValue = "k8s-global-objects"
)

// ErrNotOwned is returned when an Update or Delete targets an object that was
// not created by this controller (missing the CreatedBy label).
var ErrNotOwned = errors.New("object is not owned by k8s-global-objects")

// ErrProtectedNamespace is returned when a write targets a system namespace.
var ErrProtectedNamespace = errors.New("namespace is protected from global object writes")

var protectedNamespaces = map[string]bool{
	"kube-system":     true,
	"kube-public":     true,
	"kube-node-lease": true,
}

func ownerLabels() map[string]string {
	return map[string]string{
		ownerLabelKey: ownerLabelValue,
	}
}

func isOwned(object metav1.Object) bool {
	if object == nil {
		return false
	}
	return object.GetLabels()[ownerLabelKey] == ownerLabelValue
}

func checkProtectedNamespace(namespace string) error {
	if protectedNamespaces[namespace] {
		return fmt.Errorf("%w: %v", ErrProtectedNamespace, namespace)
	}
	return nil
}

// checkOwnership verifies that an existing object may be mutated by this controller.
func checkOwnership(kind string, object metav1.Object) error {
	if !isOwned(object) {
		log.Warnf("Refusing to modify %v %v in namespace %v: missing %v=%v label",
			kind, object.GetName(), object.GetNamespace(), ownerLabelKey, ownerLabelValue)
		return fmt.Errorf("%w: %v %v/%v", ErrNotOwned, kind, object.GetNamespace(), object.GetName())
	}
	return nil
}

// isSkippableError reports whether a sink error means the target was
// intentionally left untouched, so the sync should continue.
func isSkippableError(err error) bool {
	return errors.Is(err, ErrNotOwned) || errors.Is(err, ErrProtectedNamespace)
}
