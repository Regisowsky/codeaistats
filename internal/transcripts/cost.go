package transcripts

import "time"

// spent is the usage and cost Claude Code recorded for one model in a conversation.
type spent struct {
	tokens
	usd float64
}

type conversationModel struct{ session, model string }

type charge struct {
	when time.Time
	usd  float64
}

// settle returns the cost of each reply, and charges recorded for models without one. Recorded amounts take precedence over list prices.
// Forked conversations use list prices, because their record already includes the original conversation.
func settle(files []file, replies map[string]reply, owner map[string]string) (cost map[string]float64, extra []charge) {
	cost = map[string]float64{}
	mine := map[conversationModel][]string{}
	for id, r := range replies {
		if usd, ok := r.tokens.listed(r.model, r.when.Local().Format(time.DateOnly)); ok {
			cost[id] = usd
			key := conversationModel{owner[id], r.model}
			mine[key] = append(mine[key], id)
		}
	}
	forks := map[string]bool{}
	for _, f := range files {
		for id := range f.replies {
			if owner[id] != f.session {
				forks[f.session] = true
				break
			}
		}
	}
	for _, f := range files {
		if forks[f.session] || f.first.IsZero() {
			continue
		}
		for model, total := range f.spent {
			ids := mine[conversationModel{f.session, model}]
			if len(ids) == 0 {
				if usd, ok := total.listed(model, f.first.Local().Format(time.DateOnly)); ok && usd > 0 {
					extra = append(extra, charge{f.first, total.usd})
				}
				continue
			}
			var have tokens
			listed := 0.0
			for _, id := range ids {
				have.add(replies[id].tokens)
				listed += cost[id]
			}
			covered, scale := 1.0, 1.0
			if known := have.prompt(model); known > 0 {
				covered = min(1, total.prompt(model)/known)
			}
			if listed > 0 {
				scale = (total.usd + (1-covered)*listed) / listed
			}
			for _, id := range ids {
				cost[id] *= scale
			}
		}
	}
	return cost, extra
}
