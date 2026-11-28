package kube

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/pyahu/cli/pkg/schema"
)

// CaptureZitadelPAT stores the two PATs that ZITADEL's FirstInstance writes
// to the shared emptyDir in the iam-admin-pat Secret: the service account's
// ("pat"), for headless provisioning, and the login client's
// ("login-client.pat"), which the Login V2 sidecar needs. FirstInstance runs
// only once, so a new pod finds the emptyDir empty; the restore-pats init
// container copies both files back from this Secret. It is idempotent: once
// the Secret holds both PATs the call is a no-op.
func (c *Client) CaptureZitadelPAT(ctx context.Context, stack *schema.Stack) error {
	return c.saveZitadelPATs(ctx, stack, 60*time.Second)
}

// saveZitadelPATs copies the PATs missing from the Secret out of a ready
// ZITADEL pod, waiting up to timeout for them to appear. With a zero timeout
// it makes one attempt and gives up quietly, for the call that runs before a
// new pod template replaces the current pod.
func (c *Client) saveZitadelPATs(ctx context.Context, stack *schema.Stack, timeout time.Duration) error {
	namespace := stack.Cluster.Namespace
	saved := map[string][]byte{}
	if existing, err := c.clientset.CoreV1().Secrets(namespace).Get(ctx, zitadelPATSecretName, metav1.GetOptions{}); err == nil {
		for key, value := range existing.Data {
			saved[key] = value
		}
	} else if !apierrors.IsNotFound(err) {
		return err
	}
	missing := func() []string {
		var keys []string
		for _, key := range []string{zitadelPATKey, zitadelLoginClientPATKey} {
			if len(saved[key]) == 0 {
				keys = append(keys, key)
			}
		}
		return keys
	}
	if len(missing()) == 0 {
		return nil
	}

	read := func(ctx context.Context) (bool, error) {
		pod, err := c.zitadelPodName(ctx, namespace)
		if err != nil {
			return false, nil
		}
		for _, key := range missing() {
			out, err := c.execCapture(ctx, namespace, pod, zitadelSABootstrapContainer, []string{"cat", zitadelPATDir + "/" + key})
			if err != nil {
				continue
			}
			if value := strings.TrimSpace(out); value != "" {
				saved[key] = []byte(value)
			}
		}
		return len(missing()) == 0, nil
	}
	if timeout == 0 {
		if _, err := read(ctx); err != nil || len(saved) == 0 {
			return err
		}
	} else if err := wait.PollUntilContextTimeout(ctx, 2*time.Second, timeout, true, read); err != nil {
		return fmt.Errorf("read zitadel PATs (%s missing): %w", strings.Join(missing(), ", "), err)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: zitadelPATSecretName, Namespace: namespace, Labels: baseLabels(stack, "zitadel")},
		Data:       saved,
	}
	return c.applySecret(ctx, secret)
}

func (c *Client) zitadelPodName(ctx context.Context, namespace string) (string, error) {
	pods, err := c.clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: "app.kubernetes.io/name=zitadel"})
	if err != nil {
		return "", err
	}
	for _, pod := range pods.Items {
		if podReady(&pod) {
			return pod.Name, nil
		}
	}
	return "", fmt.Errorf("no ready zitadel pod")
}

func (c *Client) execCapture(ctx context.Context, namespace, pod, container string, command []string) (string, error) {
	req := c.clientset.CoreV1().RESTClient().Post().
		Resource("pods").Name(pod).Namespace(namespace).SubResource("exec").
		VersionedParams(&corev1.PodExecOptions{
			Container: container,
			Command:   command,
			Stdout:    true,
			Stderr:    true,
		}, scheme.ParameterCodec)

	executor, err := remotecommand.NewSPDYExecutor(c.restConfig, "POST", req.URL())
	if err != nil {
		return "", err
	}
	var stdout, stderr bytes.Buffer
	if err := executor.StreamWithContext(ctx, remotecommand.StreamOptions{Stdout: &stdout, Stderr: &stderr}); err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
