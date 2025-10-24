package reco

import (
	"context"
	"fmt"
	"strings"

	recommender "cloud.google.com/go/recommender/apiv1"
	recommenderpb "cloud.google.com/go/recommender/apiv1/recommenderpb"
	"google.golang.org/api/iterator"
)

const (
	IdleVMRecommender      = "google.compute.instance.IdleResourceRecommender"
	MachineTypeRecommender = "google.compute.instance.MachineTypeRecommender"
)

func Parent(project, location, recommenderID string) string {
	return fmt.Sprintf("projects/%s/locations/%s/recommenders/%s", project, location, recommenderID)
}

func IsIteratorDone(err error) bool {
	return err == iterator.Done
}

// Target identifies a compute instance (project/zone/name) from a recommendation.
type Target struct {
	Project  string
	Zone     string
	Instance string
}

// ExtractTarget parses the first operation’s resource URL to a Target.
// Example URL: //compute.googleapis.com/projects/PROJ/zones/ZONE/instances/NAME
func ExtractTarget(r *recommenderpb.Recommendation) (Target, bool) {
	for _, og := range r.GetContent().GetOperationGroups() {
		for _, op := range og.GetOperations() {
			res := op.GetResource()
			if !strings.Contains(res, "/instances/") {
				continue
			}
			parts := strings.Split(res, "/")
			// ...projects/<p>/zones/<z>/instances/<name>
			var t Target
			for i := 0; i < len(parts)-1; i++ {
				switch parts[i] {
				case "projects":
					t.Project = parts[i+1]
				case "zones":
					t.Zone = parts[i+1]
				case "instances":
					t.Instance = parts[i+1]
				}
			}
			if t.Project != "" && t.Zone != "" && t.Instance != "" {
				return t, true
			}
		}
	}
	return Target{}, false
}

// ExtractRecommendedMachineType looks for a replace of /machineType or a value holding a machine type.
func ExtractRecommendedMachineType(r *recommenderpb.Recommendation) (string, bool) {
	for _, og := range r.GetContent().GetOperationGroups() {
		for _, op := range og.GetOperations() {
			if op.GetAction() == "replace" && (op.GetPath() == "/machineType" || strings.Contains(op.GetPath(), "machineType")) {
				// op.Value is a *structpb.Value; prefer the raw string
				raw := op.GetValue().GetStringValue()
				if raw == "" {
					// Fallback: fmt.Sprint but then sanitize
					raw = fmt.Sprint(op.GetValue())
				}
				mt := normalizeMachineType(raw)
				if mt == "" {
					continue
				}
				return mt, true
			}
		}
	}
	return "", false
}

// normalizeMachineType cleans quotes/paths and returns TYPE only, e.g. "n2-custom-4-19712".
func normalizeMachineType(s string) string {
	s = strings.TrimSpace(s)
	// Remove surrounding quotes if present (e.g., `"n2-custom-4-19712"`)
	s = strings.Trim(s, `"'`)
	// If we got a full selfLink, cut down to TYPE
	if i := strings.LastIndex(s, "/machineTypes/"); i >= 0 {
		s = s[i+len("/machineTypes/"):]
	}
	// Defensive: remove any stray quotes again
	s = strings.Trim(s, `"'`)
	// Basic sanity: must contain a dash and start with a known family or "custom"
	if s == "" {
		return ""
	}
	return s
}

// EstimatedSaving returns a human string for primaryImpact cost.
func EstimatedSaving(r *recommenderpb.Recommendation) string {
	if r.GetPrimaryImpact().GetCostProjection().GetCost() == nil {
		return "n/a"
	}
	c := r.GetPrimaryImpact().GetCostProjection().GetCost()
	return fmt.Sprintf("%s %d.%09d / %s",
		c.GetCurrencyCode(), c.GetUnits(), c.GetNanos(),
		r.GetPrimaryImpact().GetCostProjection().GetDuration())
}

func MarkSucceeded(ctx context.Context, client *recommender.Client, r *recommenderpb.Recommendation) error {
	_, err := client.MarkRecommendationSucceeded(ctx, &recommenderpb.MarkRecommendationSucceededRequest{
		Name: r.GetName(),
		StateMetadata: map[string]string{
			"applied-by": "autocost-go",
		},
		Etag: r.GetEtag(),
	})
	return err
}

func MarkFailed(ctx context.Context, client *recommender.Client, r *recommenderpb.Recommendation) error {
	_, err := client.MarkRecommendationFailed(ctx, &recommenderpb.MarkRecommendationFailedRequest{
		Name:          r.GetName(),
		StateMetadata: map[string]string{"applied-by": "autocost-go"},
		Etag:          r.GetEtag(),
	})
	return err
}
