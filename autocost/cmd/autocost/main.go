package main

import (
	"context"
	"flag"
	"log"
	"strings"
	"time"

	recommender "cloud.google.com/go/recommender/apiv1"
	recommenderpb "cloud.google.com/go/recommender/apiv1/recommenderpb"
	"google.golang.org/api/option"

	"github.com/you/autocost/internal/apply"
	"github.com/you/autocost/internal/reco"
)

func main() {
	var project, location, recs, credFile, instance string
	var dryRun bool

	flag.StringVar(&project, "project", "", "GCP project ID (required)")
	flag.StringVar(&location, "location", "", "zone or region (e.g. us-central1-c) (required)")
	flag.StringVar(&recs, "recommenders", "google.compute.instance.IdleResourceRecommender,google.compute.instance.MachineTypeRecommender", "Comma-separated recommender IDs")
	flag.BoolVar(&dryRun, "dry-run", true, "Only print what would be done")
	flag.StringVar(&instance, "instance", "", "GCE instance name to target (optional)")
	//flag.StringVar(&allowNames, "name-allowlist", "", "Regex for instance names to allow (optional)")
	//flag.StringVar(&allowLabel, "label-selector", "", "key=value filter to allow (optional)")
	flag.StringVar(&credFile, "credentials", "", "Path to JSON credentials (optional; otherwise ADC)")

	flag.Parse()
	if project == "" || location == "" {
		log.Fatal("missing -project or -location")
	}

	ctx := context.Background()
	var opts []option.ClientOption
	if credFile != "" {
		opts = append(opts, option.WithCredentialsFile(credFile))
	}

	recClient, err := recommender.NewRESTClient(ctx, opts...)
	if err != nil {
		log.Fatalf("recommender client: %v", err)
	}
	defer recClient.Close()

	comp, err := apply.NewCompute(ctx, opts...)
	if err != nil {
		log.Fatalf("compute client: %v", err)
	}

	//var nameRe *regexp.Regexp
	//if allowNames != "" {
	//	nameRe = regexp.MustCompile(allowNames)
	//}
	//var labelK, labelV string
	//if allowLabel != "" {
	//	parts := strings.SplitN(allowLabel, "=", 2)
	//	if len(parts) == 2 {
	//		labelK, labelV = parts[0], parts[1]
	//	}
	//}

	for _, rid := range strings.Split(recs, ",") {
		rid = strings.TrimSpace(rid)
		parent := reco.Parent(project, location, rid)

		it := recClient.ListRecommendations(ctx, &recommenderpb.ListRecommendationsRequest{
			Parent: parent,
			// Only ACTIVE recs
			Filter: "stateInfo.state = ACTIVE",
		})

		log.Printf("Scanning recommender: %s", rid)

		for {
			rec, err := it.Next()
			if err != nil {
				if reco.IsIteratorDone(err) {
					break
				}
				log.Fatalf("list recommendations: %v", err)
			}

			target, ok := reco.ExtractTarget(rec)
			if !ok {
				log.Printf("skip (no compute instance target): %s", rec.GetName())
				continue
			}

			if target.Instance != instance && instance != "" {
				continue
			}
			// Filter by instance name or label if specified
			//if instance != "" && target.Instance != instance {
			//	continue
			//}
			//		if nameRe != nil && !nameRe.MatchString(target.Instance) {
			//			continue
			//		}
			//		if labelK != "" {
			//			labels, _ := comp.GetInstanceLabels(ctx, target.Project, target.Zone, target.Instance)
			//			if labels[labelK] != labelV {
			//				continue
			//			}
			//		}

			switch rid {
			case reco.IdleVMRecommender:
				log.Printf("[IDLE-VM] would stop: %s/%s (%s) saving=%s  dryRun=%v",
					target.Zone, target.Instance, target.Project, reco.EstimatedSaving(rec), dryRun)
				if dryRun {
					continue
				}
				// Stop the VM
				if err := comp.StopInstance(ctx, target.Project, target.Zone, target.Instance); err != nil {
					log.Printf("stop failed (%s): %v", target.Instance, err)
					_ = reco.MarkFailed(ctx, recClient, rec)
					continue
				}
				if err := reco.MarkSucceeded(ctx, recClient, rec); err != nil {
					log.Printf("mark succeeded failed: %v", err)
				}

			case reco.MachineTypeRecommender:
				mt, ok := reco.ExtractRecommendedMachineType(rec)
				if !ok {
					log.Printf("skip (no machine type in ops): %s", rec.GetName())
					continue
				}
				if !comp.MachineTypeExists(ctx, target.Project, target.Zone, mt) {
					log.Printf("recommended machine type %q not found in %s; skipping", mt, target.Zone)
					_ = reco.MarkFailed(ctx, recClient, rec)
					continue
				}
				log.Printf("[RIGHTSIZE] would set %s/%s → %s  saving=%s  dryRun=%v",
					target.Zone, target.Instance, mt, reco.EstimatedSaving(rec), dryRun)
				if dryRun {
					continue
				}

				// Change machine type requires STOP → SetMachineType → START
				if err := comp.StopInstance(ctx, target.Project, target.Zone, target.Instance); err != nil {
					log.Printf("stop failed: %v", err)
					_ = reco.MarkFailed(ctx, recClient, rec)
					continue
				}
				// GCE needs short URL like "zones/ZONE/machineTypes/TYPE"
				if err := comp.SetMachineType(ctx, target.Project, target.Zone, target.Instance, mt); err != nil {
					log.Printf("setMachineType failed: %v", err)
					_ = reco.MarkFailed(ctx, recClient, rec)
					continue
				}
				if err := comp.StartInstance(ctx, target.Project, target.Zone, target.Instance); err != nil {
					log.Printf("start failed: %v", err)
					_ = reco.MarkFailed(ctx, recClient, rec)
					continue
				}
				if err := reco.MarkSucceeded(ctx, recClient, rec); err != nil {
					log.Printf("mark succeeded failed: %v", err)
				}

			default:
				log.Printf("recommender not handled yet: %s", rid)
			}

			// small delay to avoid API burst
			time.Sleep(300 * time.Millisecond)
		}
	}

	log.Println("done.")
}
