package runner

import (
	"errors"
	"fmt"

	log "github.com/sirupsen/logrus"
	"k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	managedByLabelKey   = "CreatedBy"
	managedByLabelValue = "k8s-global-objects"
	// Annotation recording the namespace of the global object a replica was created from
	sourceNamespaceAnnotation = "k8s-global-objects/source-namespace"
)

// ErrSecretNotManaged is returned when an Update/Delete targets a Secret that
// was not created by this controller (or was replicated from a different source namespace).
var ErrSecretNotManaged = errors.New("secret is not managed by k8s-global-objects")

func (r *Runner) SecretList(namespace string) (secrets *v1.SecretList, err error) {
	log.Debugf("Attempting to list all Secrets from namespace %v", namespace)
	secrets, err = r.client.Clientset.CoreV1().Secrets(namespace).List(metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return secrets, nil
}

func (r *Runner) CreateSecret(namespace string, from v1.Secret) (err error) {
	log.Debugf("Creating Secret with name %v in namespace %v", from.Name, namespace)

	secret := createSecretObject(from)
	secret.ObjectMeta.Namespace = namespace

	_, err = r.client.Clientset.CoreV1().Secrets(namespace).Create(secret)
	return err
}

func (r *Runner) UpdateSecret(namespace string, from v1.Secret) (err error) {
	log.Debugf("Updating Secret with name %v in namespace %v", from.Name, namespace)

	existing, err := r.getManagedSecret(namespace, from)
	if err != nil {
		return err
	}

	secret := createSecretObject(from)
	secret.ObjectMeta.Namespace = namespace
	secret.ObjectMeta.ResourceVersion = existing.ResourceVersion

	_, err = r.client.Clientset.CoreV1().Secrets(namespace).Update(secret)
	return err
}

func (r *Runner) DeleteSecret(namespace string, from v1.Secret) (err error) {
	log.Debugf("Removing Secret %v from namespace %v", from.Name, namespace)

	existing, err := r.getManagedSecret(namespace, from)
	if err != nil {
		return err
	}

	opts := &metav1.DeleteOptions{}
	if existing.UID != "" {
		uid := existing.UID
		opts.Preconditions = &metav1.Preconditions{UID: &uid}
	}
	return r.client.Clientset.CoreV1().Secrets(namespace).Delete(from.Name, opts)
}

// getManagedSecret fetches the live Secret and verifies this controller owns it
// before any mutation is performed against it.
func (r *Runner) getManagedSecret(namespace string, from v1.Secret) (*v1.Secret, error) {
	existing, err := r.client.Clientset.CoreV1().Secrets(namespace).Get(from.Name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	if !isManagedSecret(existing, from.Namespace) {
		log.Warnf("Refusing to modify Secret %v in namespace %v: not created by %v from namespace %v", from.Name, namespace, managedByLabelValue, from.Namespace)
		return nil, fmt.Errorf("%w: %v/%v", ErrSecretNotManaged, namespace, from.Name)
	}
	return existing, nil
}

func isManagedSecret(existing *v1.Secret, sourceNamespace string) bool {
	if existing == nil || existing.Labels[managedByLabelKey] != managedByLabelValue {
		return false
	}
	if src, ok := existing.Annotations[sourceNamespaceAnnotation]; ok && src != sourceNamespace {
		return false
	}
	return true
}

func createSecretObject(from v1.Secret) *v1.Secret {
	labels := map[string]string{
		managedByLabelKey: managedByLabelValue,
	}
	annotations := map[string]string{
		sourceNamespaceAnnotation: from.Namespace,
	}

	return &v1.Secret{
		TypeMeta: metav1.TypeMeta{
			Kind:       "Secret",
			APIVersion: "v1",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:        from.Name,
			Labels:      labels,
			Annotations: annotations,
		},
		Data: from.Data,
		Type: from.Type,
	}
}
