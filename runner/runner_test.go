package runner_test

import (
	"testing"

	"time"

	"github.com/homedepot/k8s-global-objects/runner"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestRunner_Constructor(t *testing.T) {
	require := require.New(t)
	config := runner.DefaultConfig()
	runr := runner.NewRunner(config)
	require.NotNil(runr)
}

func TestRunner_Init_Fail(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	log.SetLevel(log.DebugLevel)
	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true
	config.Once = true
	config.RunInterval = 1 * time.Millisecond

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	err := runr.Init()
	require.Error(err)
}

func TestRunner_Start(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true
	config.Once = true
	config.RunInterval = 1 * time.Millisecond

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	err := runr.Start()
	require.NoError(err)
}

func TestRunner_Start_w_ADD_AnnotatedObjects(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true
	config.Once = true
	config.RunInterval = 1 * time.Millisecond
	config.SourceNamespaces = []string{"myapp"}

	// create annotated configmap
	annotatedConfigMap := configmap
	annotatedConfigMap.ObjectMeta.Name = "storeconfig-global"
	annotatedConfigMap.ObjectMeta.Annotations = map[string]string{"MakeGlobal": "true"}
	annotatedConfigMap.ObjectMeta.SelfLink = "/some/path/myapp/" + annotatedConfigMap.ObjectMeta.Name
	_, _ = config.Client.Clientset.CoreV1().ConfigMaps("myapp").Create(&annotatedConfigMap)

	// create annotated configmap with random annotation
	randomConfigMap := configmap
	randomConfigMap.ObjectMeta.Name = "random-config"
	randomConfigMap.ObjectMeta.Annotations = map[string]string{"SomeAnnotation": "true"}
	randomConfigMap.ObjectMeta.SelfLink = "/some/path/myapp/" + randomConfigMap.ObjectMeta.Name
	_, _ = config.Client.Clientset.CoreV1().ConfigMaps("myapp").Create(&randomConfigMap)

	// create annotated secret
	annotatedSecret := secret
	annotatedSecret.ObjectMeta.Name = "mykey-global"
	annotatedSecret.ObjectMeta.Annotations = map[string]string{"MakeGlobal": "true"}
	annotatedSecret.ObjectMeta.SelfLink = "/some/path/myapp/" + annotatedSecret.ObjectMeta.Name
	_, _ = config.Client.Clientset.CoreV1().Secrets("myapp").Create(&annotatedSecret)

	// create annotated secret with random annotation
	randomSecret := secret
	randomSecret.ObjectMeta.Name = "random-secret"
	randomSecret.ObjectMeta.Annotations = map[string]string{"SomeAnnotation": "true"}
	randomSecret.ObjectMeta.SelfLink = "/some/path/myapp/" + randomSecret.ObjectMeta.Name
	_, _ = config.Client.Clientset.CoreV1().Secrets("myapp").Create(&randomSecret)

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	err := runr.Start()
	require.NoError(err)

	// check that the annotated objects exist on all namespaces
	namespaces, err := runr.NamespacesList()
	require.NoError(err)
	require.NotEmpty(namespaces)

	for _, namespace := range namespaces.Items {
		t.Log("Checking namespace", namespace.Name)
		t.Log("Checking for configmap", annotatedConfigMap.Name)
		confMap, err := config.Client.Clientset.CoreV1().ConfigMaps(namespace.Name).Get(annotatedConfigMap.Name, metav1.GetOptions{})
		require.NoError(err)
		require.NotEmpty(confMap)
		require.Equal(confMap.Name, annotatedConfigMap.Name)
		require.Equal(confMap.Data, annotatedConfigMap.Data)

		t.Log("Checking for secret", annotatedSecret.Name)
		sec, err := config.Client.Clientset.CoreV1().Secrets(namespace.Name).Get(annotatedSecret.Name, metav1.GetOptions{})
		require.NoError(err)
		require.NotEmpty(sec)
		require.Equal(sec.Name, annotatedSecret.Name)
		require.Equal(sec.Data, annotatedSecret.Data)

		if namespace.Name == "myapp" {
			require.Equal(sec.Annotations, annotatedSecret.Annotations)
			require.Equal(confMap.Annotations, annotatedConfigMap.Annotations)
			continue
		}

		require.NotEqual(sec.Annotations, annotatedSecret.Annotations)
		require.NotEqual(confMap.Annotations, annotatedConfigMap.Annotations)
	}

	// triggering an to configmaps and secrets
	updatedCM := annotatedConfigMap
	updatedCM.Data = map[string]string{"updateKey": "updateData"}
	_, _ = config.Client.Clientset.CoreV1().ConfigMaps("myapp").Create(&updatedCM)

	updatedS := annotatedSecret
	updatedS.Data = map[string][]byte{"updateKey": []byte("updateData")}
	_, _ = config.Client.Clientset.CoreV1().Secrets("myapp").Create(&updatedS)
}

func TestRunner_Start_IgnoresAnnotationOutsideSourceNamespaces(t *testing.T) {
	require := require.New(t)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.SourceNamespaces = []string{"k8s-global-objects"}
	config.Once = true
	config.RunInterval = time.Millisecond

	annotatedConfigMap := v1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "outside-source-configmap",
			Namespace:   "myapp",
			Annotations: map[string]string{"MakeGlobal": "true"},
		},
		Data: map[string]string{"key": "value"},
	}
	_, err := config.Client.Clientset.CoreV1().ConfigMaps("myapp").Create(&annotatedConfigMap)
	require.NoError(err)
	annotatedSecret := v1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "outside-source-secret",
			Namespace:   "myapp",
			Annotations: map[string]string{"MakeGlobal": "true"},
		},
		Data: map[string][]byte{"key": []byte("value")},
	}
	_, err = config.Client.Clientset.CoreV1().Secrets("myapp").Create(&annotatedSecret)
	require.NoError(err)

	runr := runner.NewRunner(&config)
	defer runr.Close()
	require.NoError(runr.Start())

	_, err = config.Client.Clientset.CoreV1().ConfigMaps("default").Get(annotatedConfigMap.Name, metav1.GetOptions{})
	require.Error(err)
	_, err = config.Client.Clientset.CoreV1().ConfigMaps("k8s-global-objects").Get(annotatedConfigMap.Name, metav1.GetOptions{})
	require.Error(err)
	_, err = config.Client.Clientset.CoreV1().Secrets("default").Get(annotatedSecret.Name, metav1.GetOptions{})
	require.Error(err)
	_, err = config.Client.Clientset.CoreV1().Secrets("k8s-global-objects").Get(annotatedSecret.Name, metav1.GetOptions{})
	require.Error(err)
}

func TestRunner_Start_SkipsProtectedNamespaces(t *testing.T) {
	require := require.New(t)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.SourceNamespaces = []string{"myapp"}
	config.ProtectedNamespaces = []string{"default"}
	config.Once = true
	config.RunInterval = time.Millisecond

	annotatedConfigMap := v1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "protected-target-configmap",
			Namespace:   "myapp",
			Annotations: map[string]string{"MakeGlobal": "true"},
		},
		Data: map[string]string{"key": "value"},
	}
	_, err := config.Client.Clientset.CoreV1().ConfigMaps("myapp").Create(&annotatedConfigMap)
	require.NoError(err)

	runr := runner.NewRunner(&config)
	defer runr.Close()
	require.NoError(runr.Start())

	_, err = config.Client.Clientset.CoreV1().ConfigMaps("default").Get(annotatedConfigMap.Name, metav1.GetOptions{})
	require.Error(err)
	_, err = config.Client.Clientset.CoreV1().ConfigMaps("k8s-global-objects").Get(annotatedConfigMap.Name, metav1.GetOptions{})
	require.NoError(err)
}

func TestRunner_Start_RemoveDoesNotDeleteUnmanagedObjects(t *testing.T) {
	require := require.New(t)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.SourceNamespaces = []string{"myapp"}
	config.Once = true
	config.RunInterval = time.Millisecond

	existingConfigMap := v1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "kube-root-ca.crt"},
		Data:       map[string]string{"original": "configmap"},
	}
	_, err := config.Client.Clientset.CoreV1().ConfigMaps("default").Create(&existingConfigMap)
	require.NoError(err)
	sourceConfigMap := existingConfigMap
	sourceConfigMap.Namespace = "myapp"
	sourceConfigMap.Annotations = map[string]string{"MakeGlobal": "false"}
	_, err = config.Client.Clientset.CoreV1().ConfigMaps("myapp").Create(&sourceConfigMap)
	require.NoError(err)

	existingSecret := v1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "kube-root-ca.crt"},
		Data:       map[string][]byte{"original": []byte("secret")},
	}
	_, err = config.Client.Clientset.CoreV1().Secrets("default").Create(&existingSecret)
	require.NoError(err)
	sourceSecret := existingSecret
	sourceSecret.Namespace = "myapp"
	sourceSecret.Annotations = map[string]string{"MakeGlobal": "false"}
	_, err = config.Client.Clientset.CoreV1().Secrets("myapp").Create(&sourceSecret)
	require.NoError(err)

	runr := runner.NewRunner(&config)
	defer runr.Close()
	require.NoError(runr.Start())

	resultConfigMap, err := config.Client.Clientset.CoreV1().ConfigMaps("default").Get(existingConfigMap.Name, metav1.GetOptions{})
	require.NoError(err)
	require.Equal(existingConfigMap.Data, resultConfigMap.Data)
	resultSecret, err := config.Client.Clientset.CoreV1().Secrets("default").Get(existingSecret.Name, metav1.GetOptions{})
	require.NoError(err)
	require.Equal(existingSecret.Data, resultSecret.Data)
}
