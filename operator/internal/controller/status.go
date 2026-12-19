package controller

import (
	"context"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	gamesv1alpha1 "github.com/Gigantomachy/k8s_minecraft_server/operator/api/v1alpha1"
)

// How soon to check again while the server isn't up yet.
// A pod crashing doesn't trigger a reconcile by itself (we don't watch pods),
// so we poll until the server is available.
const notReadyRequeue = 15 * time.Second

// updateStatus works out the MinecraftServer's status from the objects
// running in the cluster, and saves it if anything changed.
func (r *MinecraftServerReconciler) updateStatus(ctx context.Context, mc *gamesv1alpha1.MinecraftServer) (ctrl.Result, error) {
	// Read what's actually running. "Not found" is fine: right after we
	// create something, it may not be in the cache yet.
	var sts appsv1.StatefulSet
	if err := r.Get(ctx, client.ObjectKeyFromObject(mc), &sts); client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	var svc corev1.Service
	if err := r.Get(ctx, client.ObjectKeyFromObject(mc), &svc); client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	// A StatefulSet names its pods <name>-0, <name>-1, ... We only ever have one.
	var pod corev1.Pod
	podKey := types.NamespacedName{Namespace: mc.Namespace, Name: mc.Name + "-0"}
	if err := r.Get(ctx, podKey, &pod); client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}

	// Build the new status on a copy, so we can compare it with the old one.
	status := mc.Status.DeepCopy()
	status.ObservedGeneration = mc.Generation
	status.ReadyReplicas = sts.Status.ReadyReplicas
	status.Endpoint = endpointFor(&svc)

	available := metav1.Condition{
		Type:               gamesv1alpha1.ConditionAvailable,
		ObservedGeneration: mc.Generation,
	}
	degraded := metav1.Condition{
		Type:               gamesv1alpha1.ConditionDegraded,
		Status:             metav1.ConditionFalse,
		Reason:             "AsExpected",
		ObservedGeneration: mc.Generation,
	}

	problemReason, problemMessage := podProblem(&pod)
	switch {
	case mc.Spec.Paused:
		available.Status = metav1.ConditionFalse
		available.Reason = "Paused"
		available.Message = "spec.paused is true; the world is kept on its volume"
	case problemReason != "":
		available.Status = metav1.ConditionFalse
		available.Reason = problemReason
		available.Message = problemMessage
		degraded.Status = metav1.ConditionTrue
		degraded.Reason = problemReason
		degraded.Message = problemMessage
	case sts.Status.ReadyReplicas > 0:
		available.Status = metav1.ConditionTrue
		available.Reason = "Running"
		available.Message = "The server is accepting players"
	default:
		available.Status = metav1.ConditionFalse
		available.Reason = "Starting"
		available.Message = "Waiting for the server to become ready"
	}

	// SetStatusCondition adds or replaces the condition with the same type.
	// It only changes lastTransitionTime when the status (True/False) flips.
	meta.SetStatusCondition(&status.Conditions, available)
	meta.SetStatusCondition(&status.Conditions, degraded)

	// Only write if something changed. A status write is itself a change to the
	// MinecraftServer, which triggers another reconcile; writing every time
	// would loop forever.
	if !equality.Semantic.DeepEqual(mc.Status, *status) {
		mc.Status = *status
		// Status().Update writes only the status part (the "status subresource").
		if err := r.Status().Update(ctx, mc); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Not up yet: check again soon. Once available, wait for the next real change.
	if available.Status != metav1.ConditionTrue && !mc.Spec.Paused {
		return ctrl.Result{RequeueAfter: notReadyRequeue}, nil
	}
	return ctrl.Result{}, nil
}

// podProblem returns a reason and message if the pod is stuck in a state that
// needs a human to fix it, or empty strings if it looks fine (or doesn't exist).
func podProblem(pod *corev1.Pod) (reason, message string) {
	for _, cs := range pod.Status.ContainerStatuses {
		if w := cs.State.Waiting; w != nil {
			switch w.Reason {
			case "CrashLoopBackOff", "ErrImagePull", "ImagePullBackOff", "CreateContainerConfigError":
				return w.Reason, fmt.Sprintf("container %q is in %s. Check: kubectl logs %s --previous",
					cs.Name, w.Reason, pod.Name)
			}
		}
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse &&
			c.Reason == corev1.PodReasonUnschedulable {
			return "Unschedulable", c.Message // e.g. "0/1 nodes are available: 1 Insufficient memory."
		}
	}
	return "", ""
}

// endpointFor returns the address players connect to, based on the Service type.
func endpointFor(svc *corev1.Service) string {
	switch svc.Spec.Type {
	case corev1.ServiceTypeLoadBalancer:
		for _, ing := range svc.Status.LoadBalancer.Ingress {
			if ing.IP != "" {
				return fmt.Sprintf("%s:%d", ing.IP, minecraftPort)
			}
			if ing.Hostname != "" {
				return fmt.Sprintf("%s:%d", ing.Hostname, minecraftPort)
			}
		}
		return "pending"
	case corev1.ServiceTypeNodePort:
		if len(svc.Spec.Ports) > 0 && svc.Spec.Ports[0].NodePort != 0 {
			return fmt.Sprintf("<node-ip>:%d", svc.Spec.Ports[0].NodePort)
		}
	}
	if svc.Spec.ClusterIP != "" {
		return fmt.Sprintf("%s:%d", svc.Spec.ClusterIP, minecraftPort)
	}
	return ""
}
