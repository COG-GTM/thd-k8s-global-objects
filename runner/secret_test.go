package runner_test

import (
	"errors"
	"testing"

	"github.com/homedepot/k8s-global-objects/runner"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestRunner_SecretList(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	secrets, err := runr.SecretList("default")
	require.NoError(err)
	require.NotEmpty(secrets)
}

func TestRunner_CreateSecret(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	newSecret := secret
	newSecret.ObjectMeta.Name = "random"
	err := runr.CreateSecret("default", newSecret)
	require.NoError(err)

	secrets, err := runr.SecretList("default")
	require.NoError(err)
	require.NotEmpty(secrets)
}

func TestRunner_CreateSecret_Fail(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	newSecret := secret
	newSecret.ObjectMeta.Name = "random"
	err := runr.CreateSecret("default", newSecret)
	require.NoError(err)

	err = runr.CreateSecret("default", newSecret)
	require.Error(err)
	require.Errorf(err, "already exists")
}

func TestRunner_UpdateSecret(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	managed := secret
	managed.ObjectMeta.Name = "managed"
	managed.ObjectMeta.Namespace = "myapp"
	err := runr.CreateSecret("default", managed)
	require.NoError(err)

	updateSecret := managed
	updateSecret.Data = map[string][]byte{"other": []byte("typeOfData")}

	err = runr.UpdateSecret("default", updateSecret)
	require.NoError(err)

	res, err := config.Client.Clientset.CoreV1().Secrets("default").Get("managed", metav1.GetOptions{})
	require.NoError(err)
	require.Equal(updateSecret.Data, res.Data)
	require.Equal("k8s-global-objects", res.Labels["CreatedBy"])
	require.Equal("myapp", res.Annotations["k8s-global-objects/source-namespace"])
}

func TestRunner_UpdateSecret_NotManaged(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	// "basic-secret" in default was not created by the controller (no CreatedBy label)
	updateSecret := secret
	updateSecret.Data = map[string][]byte{"other": []byte("typeOfData")}

	err := runr.UpdateSecret("default", updateSecret)
	require.Error(err)
	require.True(errors.Is(err, runner.ErrSecretNotManaged))

	res, err := config.Client.Clientset.CoreV1().Secrets("default").Get(secret.Name, metav1.GetOptions{})
	require.NoError(err)
	require.Equal(secret.Data, res.Data)
}

func TestRunner_UpdateSecret_OtherSource(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	managed := secret
	managed.ObjectMeta.Name = "managed"
	managed.ObjectMeta.Namespace = "myapp"
	err := runr.CreateSecret("default", managed)
	require.NoError(err)

	// same name, but originating from a different source namespace
	attacker := managed
	attacker.ObjectMeta.Namespace = appNamespace
	attacker.Data = map[string][]byte{"evil": []byte("data")}

	err = runr.UpdateSecret("default", attacker)
	require.Error(err)
	require.True(errors.Is(err, runner.ErrSecretNotManaged))

	err = runr.DeleteSecret("default", attacker)
	require.Error(err)
	require.True(errors.Is(err, runner.ErrSecretNotManaged))

	res, err := config.Client.Clientset.CoreV1().Secrets("default").Get("managed", metav1.GetOptions{})
	require.NoError(err)
	require.Equal(managed.Data, res.Data)
}

func TestRunner_DeleteSecret(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	managed := secret
	managed.ObjectMeta.Name = "managed"
	managed.ObjectMeta.Namespace = "myapp"
	err := runr.CreateSecret("default", managed)
	require.NoError(err)

	err = runr.DeleteSecret("default", managed)
	require.NoError(err)

	_, err = config.Client.Clientset.CoreV1().Secrets("default").Get("managed", metav1.GetOptions{})
	require.Error(err)
}

func TestRunner_DeleteSecret_NotManaged(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	err := runr.DeleteSecret("default", secret)
	require.Error(err)
	require.True(errors.Is(err, runner.ErrSecretNotManaged))

	res, err := config.Client.Clientset.CoreV1().Secrets("default").Get(secret.Name, metav1.GetOptions{})
	require.NoError(err)
	require.NotEmpty(res)
}

func TestRunner_DeleteSecret_Fail(t *testing.T) {
	require := require.New(t)
	log.SetLevel(log.DebugLevel)

	config := *runner.DefaultConfig()
	config.Client = fake_simple_client()
	config.Debug = true

	runr := runner.NewRunner(&config)
	require.NotNil(runr)
	defer runr.Close()

	err := runr.DeleteSecret("nonExistant", secret)
	require.Error(err)

	secret.Name = "nonExistant"
	err = runr.DeleteSecret("default", secret)
	require.Error(err)
}
