/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// MinecraftServerSpec defines the desired state of MinecraftServer
type MinecraftServerSpec struct {
	// ---- Server ----

	// eula must be true to accept the Minecraft EULA (https://aka.ms/MinecraftEULA).
	// +kubebuilder:validation:XValidation:rule="self == true",message="you must accept the Minecraft EULA"
	// +required
	EULA bool `json:"eula"`

	// version is the Minecraft Java Edition version to run, e.g. "26.3".
	// LATEST means the newest release.
	// +kubebuilder:default="LATEST"
	// +optional
	Version string `json:"version,omitempty"`

	// image is the container image to run. It picks the right Java version
	// for the Minecraft version automatically.
	// +kubebuilder:default="itzg/minecraft-server:latest"
	// +optional
	Image string `json:"image,omitempty"`

	// paused stops the server (scales it to zero) without deleting the world.
	// +optional
	Paused bool `json:"paused,omitempty"`

	// memory is the Java heap size, e.g. "2G" or "1536M".
	// +kubebuilder:validation:Pattern=`^[0-9]+[MG]$`
	// +kubebuilder:default="2G"
	// +optional
	Memory string `json:"memory,omitempty"`

	// resources overrides the container's CPU and memory requests/limits.
	// If not set, they are derived from memory.
	// +optional
	Resources *corev1.ResourceRequirements `json:"resources,omitempty"`

	// ---- Players ----

	// whitelist lists the Minecraft usernames allowed to join.
	// The whitelist is always enforced; an empty list means nobody can join.
	// +listType=set
	// +optional
	Whitelist []string `json:"whitelist,omitempty"`

	// ops lists the usernames with operator (admin) permissions.
	// +listType=set
	// +optional
	Ops []string `json:"ops,omitempty"`

	// maxPlayers is the maximum number of players online at once.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	// +kubebuilder:default=10
	// +optional
	MaxPlayers int32 `json:"maxPlayers,omitempty"`

	// ---- Gameplay ----

	// motd is the message shown in the multiplayer server list.
	// +kubebuilder:validation:MaxLength=128
	// +optional
	MOTD string `json:"motd,omitempty"`

	// difficulty of the world.
	// +kubebuilder:validation:Enum=peaceful;easy;normal;hard
	// +kubebuilder:default=normal
	// +optional
	Difficulty string `json:"difficulty,omitempty"`

	// gameMode for players joining for the first time.
	// +kubebuilder:validation:Enum=survival;creative;adventure;spectator
	// +kubebuilder:default=survival
	// +optional
	GameMode string `json:"gameMode,omitempty"`

	// extraEnv passes extra environment variables to the itzg/minecraft-server
	// container, for settings not modeled above (e.g. VIEW_DISTANCE, SEED).
	// +listType=map
	// +listMapKey=name
	// +optional
	ExtraEnv []corev1.EnvVar `json:"extraEnv,omitempty"`

	// ---- Storage ----

	// storageSize is the size of the volume holding the world.
	// +kubebuilder:default="10Gi"
	// +optional
	StorageSize resource.Quantity `json:"storageSize,omitzero"`

	// storageClassName for the world volume.
	// If not set, the cluster's default StorageClass is used.
	// +optional
	StorageClassName *string `json:"storageClassName,omitempty"`

	// ---- Networking ----

	// service controls how the server is exposed.
	// +kubebuilder:default={}
	// +optional
	Service ServiceSpec `json:"service,omitzero"`
}

// ServiceSpec controls the Service in front of the Minecraft server.
type ServiceSpec struct {
	// type of the Service. On a single-node k3s cluster, LoadBalancer
	// exposes port 25565 directly on the node.
	// +kubebuilder:validation:Enum=ClusterIP;NodePort;LoadBalancer
	// +kubebuilder:default=ClusterIP
	// +optional
	Type corev1.ServiceType `json:"type,omitempty"`

	// nodePort to use when type is NodePort. Picked automatically if not set.
	// +kubebuilder:validation:Minimum=30000
	// +kubebuilder:validation:Maximum=32767
	// +optional
	NodePort int32 `json:"nodePort,omitempty"`
}

const (
	// ConditionAvailable is True when the server is running and accepting players.
	ConditionAvailable = "Available"
	// ConditionDegraded is True when something is broken that needs a human to fix it.
	ConditionDegraded = "Degraded"
)

// MinecraftServerStatus defines the observed state of MinecraftServer.
type MinecraftServerStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// For Kubernetes API conventions, see:
	// https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties

	// conditions represent the current state of the MinecraftServer resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state

	// observedGeneration is the spec generation the controller last acted on.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// readyReplicas is 1 when the server is up and accepting players.
	// +optional
	ReadyReplicas int32 `json:"readyReplicas,omitempty"`

	// endpoint is the address players connect to.
	// +optional
	Endpoint string `json:"endpoint,omitempty"`

	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=mc
// +kubebuilder:printcolumn:name="Available",type=string,JSONPath=`.status.conditions[?(@.type=="Available")].status`
// +kubebuilder:printcolumn:name="Reason",type=string,JSONPath=`.status.conditions[?(@.type=="Available")].reason`
// +kubebuilder:printcolumn:name="Version",type=string,JSONPath=`.spec.version`
// +kubebuilder:printcolumn:name="Endpoint",type=string,JSONPath=`.status.endpoint`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// MinecraftServer is the Schema for the minecraftservers API
type MinecraftServer struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of MinecraftServer
	// +required
	Spec MinecraftServerSpec `json:"spec"`

	// status defines the observed state of MinecraftServer
	// +optional
	Status MinecraftServerStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// MinecraftServerList contains a list of MinecraftServer
type MinecraftServerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []MinecraftServer `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &MinecraftServer{}, &MinecraftServerList{})
		return nil
	})
}
