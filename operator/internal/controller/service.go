package controller

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	gamesv1alpha1 "github.com/Gigantomachy/k8s_minecraft_server/operator/api/v1alpha1"
)

const minecraftPort = 25565

// labelsFor returns the labels put on everything created for one MinecraftServer.
// The Service selects pods by these labels, so the pods created in step 3
// must carry exactly the same ones.
func labelsFor(mc *gamesv1alpha1.MinecraftServer) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       "minecraft",
		"app.kubernetes.io/instance":   mc.Name,
		"app.kubernetes.io/managed-by": "minecraft-operator",
	}
}

// reconcileService makes sure the Service for this MinecraftServer exists and matches its spec.
func (r *MinecraftServerReconciler) reconcileService(ctx context.Context, mc *gamesv1alpha1.MinecraftServer) error {
	log := logf.FromContext(ctx)

	// Only the name and namespace: CreateOrUpdate uses them to look up the existing object.
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mc.Name,
			Namespace: mc.Namespace,
		},
	}

	result, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		// This function edits svc in place. It only sets the fields we care about;
		// anything Kubernetes filled in itself (like the clusterIP) is left alone.
		svc.Labels = labelsFor(mc)
		svc.Spec.Selector = labelsFor(mc)
		svc.Spec.Type = mc.Spec.Service.Type

		if len(svc.Spec.Ports) == 0 {
			svc.Spec.Ports = []corev1.ServicePort{{}}
		}
		port := &svc.Spec.Ports[0]
		port.Name = "minecraft"
		port.Protocol = corev1.ProtocolTCP
		port.Port = minecraftPort
		port.TargetPort = intstr.FromString("minecraft") // the container port's name (step 3)

		switch {
		case svc.Spec.Type == corev1.ServiceTypeClusterIP:
			port.NodePort = 0 // ClusterIP services can't have a node port
		case mc.Spec.Service.NodePort != 0:
			port.NodePort = mc.Spec.Service.NodePort
		}

		// Mark the MinecraftServer as this Service's owner.
		return controllerutil.SetControllerReference(mc, svc, r.Scheme)
	})
	if err != nil {
		return err
	}

	log.Info("service reconciled", "service", svc.Name, "result", result) // created / updated / unchanged
	return nil
}
