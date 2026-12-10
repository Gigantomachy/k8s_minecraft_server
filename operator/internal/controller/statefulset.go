package controller

import (
	"context"
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	gamesv1alpha1 "github.com/Gigantomachy/k8s_minecraft_server/operator/api/v1alpha1"
)

// reconcileStatefulSet makes sure the StatefulSet running the Minecraft server
// exists and matches the MinecraftServer's spec.
func (r *MinecraftServerReconciler) reconcileStatefulSet(ctx context.Context, mc *gamesv1alpha1.MinecraftServer) error {
	log := logf.FromContext(ctx)

	resources, err := resourcesFor(mc)
	if err != nil {
		return err
	}

	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mc.Name,
			Namespace: mc.Namespace,
		},
	}

	result, err := controllerutil.CreateOrUpdate(ctx, r.Client, sts, func() error {
		sts.Labels = labelsFor(mc)

		// Some StatefulSet fields can only be set when it is first created;
		// Kubernetes rejects any later change to them. So only set them once.
		// (CreationTimestamp is empty until the object exists in the cluster.)
		if sts.CreationTimestamp.IsZero() {
			sts.Spec.ServiceName = mc.Name
			sts.Spec.Selector = &metav1.LabelSelector{MatchLabels: labelsFor(mc)}
			sts.Spec.VolumeClaimTemplates = []corev1.PersistentVolumeClaim{worldVolumeClaim(mc)}
		}

		// paused: scale to zero. The pod stops; the world volume stays.
		replicas := int32(1)
		if mc.Spec.Paused {
			replicas = 0
		}
		sts.Spec.Replicas = &replicas

		// Keep the world volume even if the StatefulSet is deleted or scaled down.
		sts.Spec.PersistentVolumeClaimRetentionPolicy = &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
			WhenDeleted: appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
			WhenScaled:  appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
		}

		sts.Spec.Template = podTemplate(mc, resources)

		// Mark the MinecraftServer as this StatefulSet's owner.
		return controllerutil.SetControllerReference(mc, sts, r.Scheme)
	})
	if err != nil {
		return err
	}

	log.Info("statefulset reconciled", "statefulset", sts.Name, "result", result)
	return nil
}

// worldVolumeClaim is the template for the PVC holding the world.
// The StatefulSet controller creates the actual PVC from it, named
// "data-<name>-0".
func worldVolumeClaim(mc *gamesv1alpha1.MinecraftServer) corev1.PersistentVolumeClaim {
	return corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "data",
			Labels: labelsFor(mc),
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			StorageClassName: mc.Spec.StorageClassName, // nil = cluster default
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: mc.Spec.StorageSize,
				},
			},
		},
	}
}

// podTemplate describes the pod the StatefulSet runs.
func podTemplate(mc *gamesv1alpha1.MinecraftServer, resources corev1.ResourceRequirements) corev1.PodTemplateSpec {
	gracePeriod := int64(60) // seconds to save the world before the pod is killed
	fsGroup := int64(1000)   // the image runs Minecraft as user/group 1000

	return corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			// Must match the Service's selector (labelsFor) or traffic won't reach the pod.
			Labels: labelsFor(mc),
		},
		Spec: corev1.PodSpec{
			TerminationGracePeriodSeconds: &gracePeriod,
			SecurityContext: &corev1.PodSecurityContext{
				FSGroup: &fsGroup, // makes the mounted volume writable for group 1000
			},
			Containers: []corev1.Container{{
				Name:  "minecraft",
				Image: mc.Spec.Image,
				Ports: []corev1.ContainerPort{{
					Name:          "minecraft", // the Service's targetPort refers to this name
					ContainerPort: minecraftPort,
					Protocol:      corev1.ProtocolTCP,
				}},
				Env:       envFor(mc),
				Resources: resources,
				VolumeMounts: []corev1.VolumeMount{{
					Name:      "data", // the volumeClaimTemplate's name
					MountPath: "/data",
				}},
				// mc-health is a script in the image that pings the server.
				StartupProbe:   healthProbe(10, 60), // allow up to 10 min for the first start
				ReadinessProbe: healthProbe(10, 3),
				LivenessProbe:  healthProbe(30, 3),
			}},
		},
	}
}

// envFor turns the spec into the environment variables itzg/minecraft-server reads.
func envFor(mc *gamesv1alpha1.MinecraftServer) []corev1.EnvVar {
	env := []corev1.EnvVar{
		{Name: "EULA", Value: "TRUE"}, // the CRD already guarantees spec.eula is true
		{Name: "TYPE", Value: "VANILLA"},
		{Name: "VERSION", Value: mc.Spec.Version},
		{Name: "MEMORY", Value: mc.Spec.Memory},
		{Name: "ONLINE_MODE", Value: "TRUE"},
		{Name: "ENABLE_WHITELIST", Value: "TRUE"},
		{Name: "ENFORCE_WHITELIST", Value: "TRUE"},
		{Name: "WHITELIST", Value: strings.Join(mc.Spec.Whitelist, ",")},
		{Name: "EXISTING_WHITELIST_FILE", Value: "SYNCHRONIZE"},
		{Name: "OPS", Value: strings.Join(mc.Spec.Ops, ",")},
		{Name: "MAX_PLAYERS", Value: fmt.Sprint(mc.Spec.MaxPlayers)},
		{Name: "DIFFICULTY", Value: mc.Spec.Difficulty},
		{Name: "MODE", Value: mc.Spec.GameMode},
	}
	if mc.Spec.MOTD != "" {
		env = append(env, corev1.EnvVar{Name: "MOTD", Value: mc.Spec.MOTD})
	}
	// extraEnv goes last: if a name repeats, the last value wins,
	// so users can override anything above.
	return append(env, mc.Spec.ExtraEnv...)
}

// resourcesFor returns the container's CPU and memory requests/limits.
// Unless spec.resources overrides them, memory = Java heap + 1Gi
// for the JVM's own overhead.
func resourcesFor(mc *gamesv1alpha1.MinecraftServer) (corev1.ResourceRequirements, error) {
	if mc.Spec.Resources != nil {
		// DeepCopy so we never share data with the cached object.
		return *mc.Spec.Resources.DeepCopy(), nil
	}

	// spec.memory looks like "2G" or "1536M" (enforced by the CRD).
	// Java's "2G" means 2 GiB, which Kubernetes writes as "2Gi".
	heap, err := resource.ParseQuantity(mc.Spec.Memory + "i")
	if err != nil {
		return corev1.ResourceRequirements{}, fmt.Errorf("invalid memory %q: %w", mc.Spec.Memory, err)
	}
	memory := heap.DeepCopy()
	memory.Add(resource.MustParse("1Gi"))

	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("500m"),
			corev1.ResourceMemory: memory,
		},
		Limits: corev1.ResourceList{
			corev1.ResourceMemory: memory, // no CPU limit: limits cause lag spikes
		},
	}, nil
}

// healthProbe runs the image's mc-health check every periodSeconds and
// gives up after failureThreshold failures in a row.
func healthProbe(periodSeconds, failureThreshold int32) *corev1.Probe {
	return &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{
			Exec: &corev1.ExecAction{Command: []string{"mc-health"}},
		},
		PeriodSeconds:    periodSeconds,
		FailureThreshold: failureThreshold,
		TimeoutSeconds:   5,
	}
}
