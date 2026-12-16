// Copyright 2026 NVIDIA CORPORATION
// SPDX-License-Identifier: Apache-2.0

package v2alpha2

import (
	"context"
	"errors"
	"fmt"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/kai-scheduler/api/constants"
)

func (r *Reservation) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr, r).
		WithValidator(&Reservation{}).
		Complete()
}

func (_ *Reservation) ValidateCreate(ctx context.Context, reservation *Reservation) (admission.Warnings, error) {
	if err := validateReservationSpec(&reservation.Spec); err != nil {
		log.FromContext(ctx).Info("Reservation spec validation failed",
			"namespace", reservation.Namespace, "name", reservation.Name, "error", err)
		return nil, err
	}
	return nil, nil
}

// ValidateUpdate has nothing to check: the CRD schema rejects any spec change.
func (_ *Reservation) ValidateUpdate(_ context.Context, _ *Reservation, _ *Reservation) (admission.Warnings, error) {
	return nil, nil
}

func (_ *Reservation) ValidateDelete(_ context.Context, _ *Reservation) (admission.Warnings, error) {
	return nil, nil
}

// validateReservationSpec rejects what the first version cannot place: templates without
// resource requests, fractional GPUs and resource claims.
func validateReservationSpec(spec *ReservationSpec) error {
	var errs []error
	if spec.TTL != nil && spec.TTL.Duration < 0 {
		errs = append(errs, fmt.Errorf("ttl must not be negative, got %s", spec.TTL.Duration))
	}
	if _, err := metav1.LabelSelectorAsSelector(&spec.Consumers.PodSelector); err != nil {
		errs = append(errs, fmt.Errorf("consumers.podSelector: %w", err))
	}
	errs = append(errs, validateReservationTemplate(&spec.Template)...)
	return errors.Join(errs...)
}

func validateReservationTemplate(template *v1.PodTemplateSpec) []error {
	var errs []error
	for _, key := range []string{constants.GpuFraction, constants.GpuMemory} {
		if _, found := template.Annotations[key]; found {
			errs = append(errs, fmt.Errorf("template annotation %s: fractional GPU reservations are not supported", key))
		}
	}
	if len(template.Spec.ResourceClaims) > 0 {
		errs = append(errs, errors.New("template.spec.resourceClaims: reservations with resource claims are not supported"))
	}
	if len(template.Spec.Containers) == 0 {
		return append(errs, errors.New("template.spec.containers: at least one container is required"))
	}
	hasRequests := false
	for _, container := range template.Spec.Containers {
		if len(container.Resources.Claims) > 0 {
			errs = append(errs, fmt.Errorf("container %s: reservations with resource claims are not supported", container.Name))
		}
		if len(container.Resources.Requests) > 0 {
			hasRequests = true
		}
	}
	if !hasRequests {
		errs = append(errs, errors.New("template: at least one container must request resources"))
	}
	return errs
}
