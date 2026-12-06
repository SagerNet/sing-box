package rule

import (
	"context"
	"maps"
	"runtime"
	"slices"
	"time"

	"github.com/sagernet/fswatch"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
)

type RuleSetUpdater struct {
	ctx           context.Context
	cancel        context.CancelFunc
	logger        logger.Logger
	ruleSets      []*RemoteRuleSet
	localRuleSets []*LocalRuleSet
	watcher       *fswatch.Watcher
}

func NewRuleSetUpdater(ctx context.Context, logger logger.Logger, ruleSets []adapter.RuleSet) *RuleSetUpdater {
	var (
		remoteRuleSets []*RemoteRuleSet
		localRuleSets  []*LocalRuleSet
	)
	for _, ruleSet := range ruleSets {
		switch typedRuleSet := ruleSet.(type) {
		case *RemoteRuleSet:
			remoteRuleSets = append(remoteRuleSets, typedRuleSet)
		case *LocalRuleSet:
			if typedRuleSet.path != "" {
				localRuleSets = append(localRuleSets, typedRuleSet)
			}
		}
	}
	if len(remoteRuleSets) == 0 && len(localRuleSets) == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	return &RuleSetUpdater{
		ctx:           ctx,
		cancel:        cancel,
		logger:        logger,
		ruleSets:      remoteRuleSets,
		localRuleSets: localRuleSets,
	}
}

func (u *RuleSetUpdater) Start() {
	u.startWatcher()
	if len(u.ruleSets) > 0 {
		go u.loopUpdate()
	}
}

func (u *RuleSetUpdater) startWatcher() {
	watchedRuleSets := make(map[string][]*LocalRuleSet)
	for _, ruleSet := range u.localRuleSets {
		if ruleSet.refs.Load() > 0 {
			watchedRuleSets[ruleSet.path] = append(watchedRuleSets[ruleSet.path], ruleSet)
		}
	}
	u.localRuleSets = nil
	if len(watchedRuleSets) == 0 {
		return
	}
	watcher, err := fswatch.NewWatcher(fswatch.Options{
		Path: slices.Collect(maps.Keys(watchedRuleSets)),
		Callback: func(path string) {
			for _, ruleSet := range watchedRuleSets[path] {
				ruleSet.updateOnce()
			}
		},
		Logger: u.logger,
	})
	if err != nil {
		u.logger.Error(E.Cause(err, "create rule-set file watcher"))
		return
	}
	err = watcher.Start()
	if err != nil {
		u.logger.Error(E.Cause(err, "watch rule-set files"))
		return
	}
	u.watcher = watcher
}

func (u *RuleSetUpdater) Close() error {
	u.cancel()
	return common.Close(common.PtrOrNil(u.watcher))
}

func (u *RuleSetUpdater) loopUpdate() {
	nextUpdates := make([]time.Time, len(u.ruleSets))
	for i, ruleSet := range u.ruleSets {
		nextUpdates[i] = ruleSet.lastUpdated.Add(ruleSet.updateInterval)
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-u.ctx.Done():
			return
		case <-timer.C:
		}
		now := time.Now()
		var updated bool
		for i, ruleSet := range u.ruleSets {
			if now.Before(nextUpdates[i]) {
				continue
			}
			ruleSet.updateOnce()
			nextUpdates[i] = now.Add(ruleSet.updateInterval)
			updated = true
		}
		if updated {
			runtime.GC()
		}
		timer.Reset(waitUntilNext(nextUpdates))
	}
}

func waitUntilNext(nextUpdates []time.Time) time.Duration {
	next := nextUpdates[0]
	for _, nextUpdate := range nextUpdates[1:] {
		if nextUpdate.Before(next) {
			next = nextUpdate
		}
	}
	wait := time.Until(next)
	if wait < 0 {
		return 0
	}
	return wait
}
