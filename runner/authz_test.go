package runner_test

import (
	"testing"
	"time"

	"github.com/homedepot/k8s-global-objects/runner"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func authzTestRunner(t *testing.T) (*runner.Runner, *runner.K8S) {
	log.SetLevel(log.DebugLevel)
	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true
	config.Once = true
	config.RunInterval = 1 * time.Millisecond
	runr := runner.NewRunner(&config)
	require.NotNil(t, runr)
	t.Cleanup(runr.Close)
	return runr, config.Client
}

// A tenant namespace that is not an authorized source must not be able to push objects into other namespaces.
func TestRunner_Start_UntrustedSourceNamespace_Refused(t *testing.T) {
	require := require.New(t)
	runr, client := authzTestRunner(t)

	attackerCM := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "attacker-global", Namespace: "myapp",
		Annotations: map[string]string{"MakeGlobal": "true"},
	}, Data: map[string]string{"evil": "data"}}
	_, err := client.Clientset.CoreV1().ConfigMaps("myapp").Create(&attackerCM)
	require.NoError(err)

	attackerSecret := v1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: "attacker-global", Namespace: "myapp",
		Annotations: map[string]string{"MakeGlobal": "true"},
	}, Data: map[string][]byte{"evil": []byte("data")}}
	_, err = client.Clientset.CoreV1().Secrets("myapp").Create(&attackerSecret)
	require.NoError(err)

	// MakeGlobal=false from an untrusted namespace must not delete objects elsewhere either
	removeCM := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "victim", Namespace: "myapp",
		Annotations: map[string]string{"MakeGlobal": "false"},
	}}
	_, err = client.Clientset.CoreV1().ConfigMaps("myapp").Create(&removeCM)
	require.NoError(err)
	victimCM := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "victim", Namespace: "default",
		Labels: map[string]string{"CreatedBy": "k8s-global-objects"},
	}, Data: map[string]string{"keep": "me"}}
	_, err = client.Clientset.CoreV1().ConfigMaps("default").Create(&victimCM)
	require.NoError(err)

	require.NoError(runr.Start())

	for _, ns := range []string{"default", appNamespace} {
		_, err := client.Clientset.CoreV1().ConfigMaps(ns).Get("attacker-global", metav1.GetOptions{})
		require.Error(err, "configmap replicated into %v from untrusted namespace", ns)
		_, err = client.Clientset.CoreV1().Secrets(ns).Get("attacker-global", metav1.GetOptions{})
		require.Error(err, "secret replicated into %v from untrusted namespace", ns)
	}
	res, err := client.Clientset.CoreV1().ConfigMaps("default").Get("victim", metav1.GetOptions{})
	require.NoError(err, "configmap deleted on behalf of untrusted namespace")
	require.Equal(victimCM.Data, res.Data)
}

// Objects from the authorized source namespace still replicate, but never into protected system namespaces.
func TestRunner_Start_ProtectedNamespace_Refused(t *testing.T) {
	require := require.New(t)
	runr, client := authzTestRunner(t)

	_, err := client.Clientset.CoreV1().Namespaces().Create(&v1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kube-system"}})
	require.NoError(err)

	globalCM := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "storeconfig-global", Namespace: appNamespace,
		Annotations: map[string]string{"MakeGlobal": "true"},
	}, Data: map[string]string{"some": "config"}}
	_, err = client.Clientset.CoreV1().ConfigMaps(appNamespace).Create(&globalCM)
	require.NoError(err)
	globalSecret := v1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: "mykey-global", Namespace: appNamespace,
		Annotations: map[string]string{"MakeGlobal": "true"},
	}, Data: map[string][]byte{"some": []byte("secret")}}
	_, err = client.Clientset.CoreV1().Secrets(appNamespace).Create(&globalSecret)
	require.NoError(err)

	// a managed copy left in kube-system by an earlier version must not be touched either
	legacyCM := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "legacy-global", Namespace: "kube-system",
		Labels: map[string]string{"CreatedBy": "k8s-global-objects"},
	}, Data: map[string]string{"old": "data"}}
	_, err = client.Clientset.CoreV1().ConfigMaps("kube-system").Create(&legacyCM)
	require.NoError(err)
	legacySource := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "legacy-global", Namespace: appNamespace,
		Annotations: map[string]string{"MakeGlobal": "true"},
	}, Data: map[string]string{"new": "data"}}
	_, err = client.Clientset.CoreV1().ConfigMaps(appNamespace).Create(&legacySource)
	require.NoError(err)

	require.NoError(runr.Start())

	res, err := client.Clientset.CoreV1().ConfigMaps("default").Get(globalCM.Name, metav1.GetOptions{})
	require.NoError(err)
	require.Equal(globalCM.Data, res.Data)
	sec, err := client.Clientset.CoreV1().Secrets("default").Get(globalSecret.Name, metav1.GetOptions{})
	require.NoError(err)
	require.Equal(globalSecret.Data, sec.Data)

	_, err = client.Clientset.CoreV1().ConfigMaps("kube-system").Get(globalCM.Name, metav1.GetOptions{})
	require.Error(err, "global configmap written into kube-system")
	_, err = client.Clientset.CoreV1().Secrets("kube-system").Get(globalSecret.Name, metav1.GetOptions{})
	require.Error(err, "global secret written into kube-system")
	res, err = client.Clientset.CoreV1().ConfigMaps("kube-system").Get(legacyCM.Name, metav1.GetOptions{})
	require.NoError(err)
	require.Equal(legacyCM.Data, res.Data, "managed configmap in kube-system overwritten")
}

func foreignConfigMapMaps(t *testing.T, runr *runner.Runner) map[string]*runner.NamespaceConfigMaps {
	configMapMaps := make(map[string]*runner.NamespaceConfigMaps)
	for _, tt := range k8s_client {
		list, err := runr.ConfigMapList(tt.namespace)
		require.NoError(t, err)
		configMapMaps[tt.namespace] = &runner.NamespaceConfigMaps{Configmaps: list.Items}
	}
	return configMapMaps
}

func foreignSecretMaps(t *testing.T, runr *runner.Runner) map[string]*runner.NamepaceSecrets {
	secretMaps := make(map[string]*runner.NamepaceSecrets)
	for _, tt := range k8s_client {
		list, err := runr.SecretList(tt.namespace)
		require.NoError(t, err)
		secretMaps[tt.namespace] = &runner.NamepaceSecrets{Secrets: list.Items}
	}
	return secretMaps
}

// A same-named ConfigMap the controller did not create must be neither overwritten nor deleted.
func TestEngine_ForeignOwnedConfigMap_Refused(t *testing.T) {
	require := require.New(t)
	runr, client := authzTestRunner(t)

	foreign := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "shared-name", Namespace: "default"},
		Data: map[string]string{"owner": "victim"}}
	_, err := client.Clientset.CoreV1().ConfigMaps("default").Create(&foreign)
	require.NoError(err)

	global := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "shared-name", Namespace: appNamespace},
		Data: map[string]string{"owner": "global"}}

	require.NoError(runr.AddAnnotatedConfigMap(foreignConfigMapMaps(t, runr), "default", global))
	res, err := client.Clientset.CoreV1().ConfigMaps("default").Get(foreign.Name, metav1.GetOptions{})
	require.NoError(err)
	require.Equal(foreign.Data, res.Data, "foreign-owned configmap overwritten")

	require.NoError(runr.RemoveAnnotatedConfigMap(foreignConfigMapMaps(t, runr), "default", global))
	res, err = client.Clientset.CoreV1().ConfigMaps("default").Get(foreign.Name, metav1.GetOptions{})
	require.NoError(err, "foreign-owned configmap deleted")
	require.Equal(foreign.Data, res.Data)
}

// A same-named Secret the controller did not create must be neither overwritten nor deleted.
func TestEngine_ForeignOwnedSecret_Refused(t *testing.T) {
	require := require.New(t)
	runr, client := authzTestRunner(t)

	foreign := v1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "shared-name", Namespace: "default"},
		Data: map[string][]byte{"owner": []byte("victim")}}
	_, err := client.Clientset.CoreV1().Secrets("default").Create(&foreign)
	require.NoError(err)

	global := v1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "shared-name", Namespace: appNamespace},
		Data: map[string][]byte{"owner": []byte("global")}}

	require.NoError(runr.AddAnnotatedSecret(foreignSecretMaps(t, runr), "default", global))
	res, err := client.Clientset.CoreV1().Secrets("default").Get(foreign.Name, metav1.GetOptions{})
	require.NoError(err)
	require.Equal(foreign.Data, res.Data, "foreign-owned secret overwritten")

	require.NoError(runr.RemoveAnnotatedSecret(foreignSecretMaps(t, runr), "default", global))
	res, err = client.Clientset.CoreV1().Secrets("default").Get(foreign.Name, metav1.GetOptions{})
	require.NoError(err, "foreign-owned secret deleted")
	require.Equal(foreign.Data, res.Data)
}

// Objects the controller created itself are still kept in sync and removed.
func TestEngine_ManagedConfigMap_UpdatedAndRemoved(t *testing.T) {
	require := require.New(t)
	runr, client := authzTestRunner(t)

	global := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "managed", Namespace: appNamespace},
		Data: map[string]string{"v": "1"}}
	require.NoError(runr.AddAnnotatedConfigMap(foreignConfigMapMaps(t, runr), "default", global))

	global.Data = map[string]string{"v": "2"}
	require.NoError(runr.AddAnnotatedConfigMap(foreignConfigMapMaps(t, runr), "default", global))
	res, err := client.Clientset.CoreV1().ConfigMaps("default").Get(global.Name, metav1.GetOptions{})
	require.NoError(err)
	require.Equal(global.Data, res.Data)

	require.NoError(runr.RemoveAnnotatedConfigMap(foreignConfigMapMaps(t, runr), "default", global))
	_, err = client.Clientset.CoreV1().ConfigMaps("default").Get(global.Name, metav1.GetOptions{})
	require.Error(err)
}

// MakeGlobal=false from an authorized source still removes the controller's replicas through Start.
func TestRunner_Start_AuthorizedSourceRemoval(t *testing.T) {
	require := require.New(t)
	runr, client := authzTestRunner(t)

	globalCM := v1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "retired-global", Namespace: appNamespace,
		Annotations: map[string]string{"MakeGlobal": "true"},
	}, Data: map[string]string{"some": "config"}}
	_, err := client.Clientset.CoreV1().ConfigMaps(appNamespace).Create(&globalCM)
	require.NoError(err)
	globalSecret := v1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: "retired-global", Namespace: appNamespace,
		Annotations: map[string]string{"MakeGlobal": "true"},
	}, Data: map[string][]byte{"some": []byte("secret")}}
	_, err = client.Clientset.CoreV1().Secrets(appNamespace).Create(&globalSecret)
	require.NoError(err)

	require.NoError(runr.Start())
	_, err = client.Clientset.CoreV1().ConfigMaps("default").Get(globalCM.Name, metav1.GetOptions{})
	require.NoError(err)
	_, err = client.Clientset.CoreV1().Secrets("default").Get(globalSecret.Name, metav1.GetOptions{})
	require.NoError(err)

	globalCM.Annotations = map[string]string{"MakeGlobal": "false"}
	_, err = client.Clientset.CoreV1().ConfigMaps(appNamespace).Update(&globalCM)
	require.NoError(err)
	globalSecret.Annotations = map[string]string{"MakeGlobal": "false"}
	_, err = client.Clientset.CoreV1().Secrets(appNamespace).Update(&globalSecret)
	require.NoError(err)

	// a Once runner is closed after its first sync, so run the next sync with a new one
	runr = runner.NewRunner(&runner.Config{Client: client, RunInterval: time.Millisecond, Once: true, SourceNamespaces: []string{appNamespace}})
	defer runr.Close()
	require.NoError(runr.Start())
	_, err = client.Clientset.CoreV1().ConfigMaps("default").Get(globalCM.Name, metav1.GetOptions{})
	require.Error(err, "managed configmap replica not removed")
	_, err = client.Clientset.CoreV1().Secrets("default").Get(globalSecret.Name, metav1.GetOptions{})
	require.Error(err, "managed secret replica not removed")
	_, err = client.Clientset.CoreV1().ConfigMaps(appNamespace).Get(globalCM.Name, metav1.GetOptions{})
	require.NoError(err, "source configmap must stay")
}
