# What this tool does

* Lists **ACTIVE** recommendations for selected recommenders (idle VMs, rightsizing).
* Applies each one via the appropriate product API (e.g., Compute Engine).
* Marks the recommendation **SUCCEEDED** with its `etag` for auditability.
* Supports **dry-run** (default), label/regex filters, and explicit allow-lists.

The Recommender IDs you’ll use are:

* `google.compute.instance.IdleResourceRecommender` (idle VM → stop VM)
* `google.compute.instance.MachineTypeRecommender` (rightsizing → change machine type)

The API flow (list → apply → mark succeeded) follows Google’s guidance. 

---

# Prereqs

1. **Enable APIs** in your project:

   * Recommender API, Compute Engine API. 
2. **Service account roles** (least-privilege; you can split across identities):

   * `roles/recommender.computeViewer` (list) or `roles/recommender.computeAdmin` (update states),
   * `roles/compute.instanceAdmin.v1` (stop/start/setMachineType),
   * `roles/compute.viewer` (read instance),
   * Optionally `roles/logging.logWriter` if you add logging.
     (Rightsizing/idle-VM docs show the needed permissions for apply steps.)
3. **Auth**: Use Application Default Credentials (ADC), e.g. on a CI runner with `GOOGLE_APPLICATION_CREDENTIALS` set.

# Project layout

```
autocost/
  go.mod
  go.sum
  cmd/autocost/main.go
  internal/reco/reco.go
  internal/apply/compute_apply.go
```
# Run it

```bash
# 1) set ADC or pass -credentials
export GOOGLE_APPLICATION_CREDENTIALS=/path/sa.json

# 2) DRY RUN (recommended first)
go run ./cmd/autocost \
  -project=my-project \
  -location=us-central1-c \
  -instance=<optional>

# 3) Apply for real
go run ./cmd/autocost \
  -project=my-project \
  -location=us-central1-c \
  -dry-run=false
```
Disclaimer: AI generated code; fixed bugs, added instance flag for single VM targetting. 
