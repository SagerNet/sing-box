package option

import (
	"github.com/sagernet/sing-box/schema"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
)

type OutboundReference struct {
	Tag        string
	Parameters json.RawMessage
}

func (r *OutboundReference) UnmarshalJSON(data []byte) error {
	var tag string
	if len(data) == 0 || data[0] != '{' {
		err := json.Unmarshal(data, &tag)
		if err != nil {
			return err
		}
		*r = OutboundReference{Tag: tag}
		return nil
	}
	var fields map[string]json.RawMessage
	err := json.Unmarshal(data, &fields)
	if err != nil {
		return err
	}
	if rawTag, loaded := fields["tag"]; loaded {
		err = json.Unmarshal(rawTag, &tag)
		if err != nil {
			return E.Cause(err, "tag")
		}
		delete(fields, "tag")
	}
	if tag == "" {
		return E.New("missing outbound reference tag")
	}
	*r = OutboundReference{Tag: tag}
	if len(fields) > 0 {
		r.Parameters, err = json.Marshal(fields)
	}
	return err
}

func (r OutboundReference) MarshalJSON() ([]byte, error) {
	if len(r.Parameters) == 0 {
		return json.Marshal(r.Tag)
	}
	fields := make(map[string]json.RawMessage)
	if err := json.Unmarshal(r.Parameters, &fields); err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return json.Marshal(r.Tag)
	}
	tag, err := json.Marshal(r.Tag)
	if err != nil {
		return nil, err
	}
	fields["tag"] = tag
	return json.Marshal(fields)
}

func (r OutboundReference) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("OutboundReference", func() (*schema.Node, error) {
		objectForm := schema.LooseObject()
		objectForm.Properties.Put("tag", schema.TagReferenceNode("outbound"))
		objectForm.Required = []string{"tag"}
		return schema.AnyOf(schema.TagReferenceNode("outbound"), objectForm), nil
	})
}
