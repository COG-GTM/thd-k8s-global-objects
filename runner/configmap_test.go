package runner_test

import (
	"errors"
	"testing"

	"github.com/homedepot/k8s-global-objects/runner"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestRunner_ConfigMapList(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	configmaps, err := runr.ConfigMapList("default")
	require.NoError(err)
	require.NotEmpty(configmaps)
}

func TestRunner_CreateConfigMap(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	newConfigMap := configmap
	newConfigMap.ObjectMeta.Name = "random"
	err := runr.CreateConfigMap("default", newConfigMap)
	require.NoError(err)

	configmaps, err := runr.ConfigMapList("default")
	require.NoError(err)
	require.NotEmpty(configmaps)
}

func TestRunner_CreateConfigMap_Fail(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	newConfigMap := configmap
	newConfigMap.ObjectMeta.Name = "random"
	err := runr.CreateConfigMap("default", newConfigMap)
	require.NoError(err)

	err = runr.CreateConfigMap("default", newConfigMap)
	require.Error(err)
	require.Errorf(err, "already exists")
}

func TestRunner_UpdateConfigMap(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	configmaps, err := runr.ConfigMapList("default")
	require.NoError(err)
	require.NotEmpty(configmaps)

	updateConfigMap := configmap
	updateConfigMap.Data = map[string]string{"NewKey": "withNewData"}

	err = runr.UpdateConfigMap("default", updateConfigMap)
	require.NoError(err)

	configmaps, err = runr.ConfigMapList("default")
	require.NoError(err)
	require.Equal(configmaps.Items[0].Data, updateConfigMap.Data)
	require.NotEmpty(configmaps)
}

func TestRunner_DeleteConfigMap(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	err := runr.DeleteConfigMap("default", configmap)
	require.NoError(err)
}

func TestRunner_DeleteConfigMap_Fail(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	err := runr.DeleteConfigMap("nonExistant", configmap)
	require.Error(err)

	configmap.Name = "nonExistant"
	err = runr.DeleteConfigMap("default", configmap)
	require.Error(err)
}

func TestRunner_UpdateConfigMap_NotOwned(t *testing.T) {
	require := require.New(t)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	updateConfigMap := unownedConfigMap
	updateConfigMap.Data = map[string]string{"other": "data"}

	err := runr.UpdateConfigMap("default", updateConfigMap)
	require.Error(err)
	require.True(errors.Is(err, runner.ErrNotOwned))

	result, err := config.Client.Clientset.CoreV1().ConfigMaps("default").Get("unowned-configmap", metav1.GetOptions{})
	require.NoError(err)
	require.Equal(map[string]string{"some": "data"}, result.Data)
}

func TestRunner_DeleteConfigMap_NotOwned(t *testing.T) {
	require := require.New(t)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	err := runr.DeleteConfigMap("default", unownedConfigMap)
	require.Error(err)
	require.True(errors.Is(err, runner.ErrNotOwned))

	result, err := config.Client.Clientset.CoreV1().ConfigMaps("default").Get("unowned-configmap", metav1.GetOptions{})
	require.NoError(err)
	require.Equal(map[string]string{"some": "data"}, result.Data)
}

func TestRunner_CreateConfigMap_ProtectedNamespace(t *testing.T) {
	require := require.New(t)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	newConfigMap := configmap
	newConfigMap.Name = "protected-configmap"
	err := runr.CreateConfigMap("kube-system", newConfigMap)
	require.Error(err)
	require.True(errors.Is(err, runner.ErrProtectedNamespace))
}
