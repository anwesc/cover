package uiprovider

// Endpoint describes one wire protocol supported by a provider. A provider may
// expose several protocols, but each proxy still selects exactly one endpoint.
type Endpoint struct {
	Protocol string   `json:"protocol"`
	URL      string   `json:"url"`
	Models   []string `json:"models"`
	Native   bool     `json:"native"`
}

// Endpoints returns the provider capabilities. Existing single-protocol
// records keep using their legacy fields without a migration write.
func (p Provider) Endpoints() []Endpoint {
	if len(p.Protocols) > 0 {
		return p.Protocols
	}
	if p.Protocol == "" {
		return nil
	}
	return []Endpoint{{Protocol: p.Protocol, URL: p.URL, Models: p.Models, Native: p.Native}}
}

func (p Provider) EndpointFor(protocol string) (Endpoint, bool) {
	for _, ep := range p.Endpoints() {
		if ep.Protocol == protocol {
			return ep, true
		}
	}
	return Endpoint{}, false
}
