package zlog

type Stream int

//go:generate go tool enumer -type=Stream -trimprefix=Stream -transform=snake -text
const (
	StreamUnspecified Stream = iota
	// StreamRuntime is for top-level commands, such as starting the application or running migrations.
	StreamRuntime
	// StreamReady is for readiness and liveness checks.
	StreamReady
	// StreamRequest is for API request handling.
	StreamRequest
	// StreamService is for internal services.
	StreamService
	// StreamStorage is for storage
	StreamStorage
)

// group is the name a stream's attributes are nested under. It is the
// stream's name unless that name is one of the line's own top-level keys:
// a group named service would sit beside, and in a JSON line override, the
// service every line carries, so a log backend that reads service as the
// line's service (Datadog does) would file the line under an object.
func (s Stream) group() string {
	if s == StreamService {
		return "svc"
	}
	return s.String()
}
