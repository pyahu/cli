package kube

import (
	"context"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/pyahu/cli/pkg/schema"
)

// applyLGTM runs grafana/otel-lgtm: OTLP on the host ports, Grafana at
// grafana.localhost. The image is built for development and keeps its data in
// the pod, so a restart starts empty.
func (c *Client) applyLGTM(ctx context.Context, stack *schema.Stack) error {
	namespace := stack.Cluster.Namespace
	serviceLabels := baseLabels(stack, "lgtm")
	serviceLabels["app.kubernetes.io/name"] = "lgtm"
	selector := map[string]string{"app.kubernetes.io/name": "lgtm", "pyahu.io/stack": stack.Metadata.Name}

	if err := c.applyService(ctx, lgtmService(namespace, serviceLabels, selector)); err != nil {
		return err
	}
	if err := c.applyDeployment(ctx, lgtmDeployment(stack, serviceLabels, selector)); err != nil {
		return err
	}
	return c.applyIngress(ctx, httpIngress("lgtm", namespace, serviceLabels, "grafana.localhost", "lgtm", 3000, stack.LocalTLSEnabled(), stack.LocalTLSSecretName()))
}

func lgtmService(namespace string, serviceLabels map[string]string, selector map[string]string) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: "lgtm", Namespace: namespace, Labels: serviceLabels},
		Spec: corev1.ServiceSpec{
			Type:     corev1.ServiceTypeNodePort,
			Selector: selector,
			Ports: []corev1.ServicePort{
				{Name: "otlp-http", Port: 4318, TargetPort: intstr.FromInt(4318), NodePort: nodePortOTLPHTTP},
				{Name: "otlp-grpc", Port: 4317, TargetPort: intstr.FromInt(4317), NodePort: nodePortOTLPGRPC},
				{Name: "grafana", Port: 3000, TargetPort: intstr.FromInt(3000)},
			},
		},
	}
}

func lgtmDeployment(stack *schema.Stack, serviceLabels map[string]string, selector map[string]string) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "lgtm", Namespace: stack.Cluster.Namespace, Labels: serviceLabels},
		Spec: appsv1.DeploymentSpec{
			Replicas: int32p(1),
			Selector: &metav1.LabelSelector{MatchLabels: selector},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: selector},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{
						Name:  "lgtm",
						Image: stack.Services.LGTM.Image,
						Ports: []corev1.ContainerPort{
							{Name: "otlp-http", ContainerPort: 4318},
							{Name: "otlp-grpc", ContainerPort: 4317},
							{Name: "grafana", ContainerPort: 3000},
						},
						// The image writes /tmp/ready once every component accepts data.
						ReadinessProbe: execProbe([]string{"test", "-f", "/tmp/ready"}, 10, 5),
						LivenessProbe:  httpProbe("/api/health", 3000, 60, 20),
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m"), corev1.ResourceMemory: resource.MustParse("512Mi")},
							Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("1536Mi")},
						},
					}},
				},
			},
		},
	}
}
