package campaigns

import "github.com/riverqueue/river"

// EmailWorker is s's send_campaign_email worker, for tests that call Work directly with a
// chosen attempt.
func EmailWorker(s *Service) river.Worker[SendCampaignEmailArgs] {
	return &sendCampaignEmailWorker{svc: s}
}
