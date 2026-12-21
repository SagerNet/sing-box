package group

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

func bindMembers(ctx context.Context, references []option.OutboundReference) ([]string, error) {
	if len(references) == 0 {
		return nil, E.New("missing tags")
	}
	tags := make([]string, len(references))
	seen := make(map[string]bool, len(references))
	for i, reference := range references {
		if len(reference.Parameters) == 0 {
			if seen[reference.Tag] {
				return nil, E.New("duplicate tag: ", reference.Tag)
			}
			seen[reference.Tag] = true
		}
		err := adapter.BindOutboundReference(ctx, reference, &tags[i])
		if err != nil {
			return nil, E.Cause(err, "outbounds[", i, "]")
		}
	}
	return tags, nil
}
