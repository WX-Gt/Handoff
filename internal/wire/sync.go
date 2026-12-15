package wire

// SyncRequest never carries an arbitrary path to be read on the host.
type SyncRequest struct {
	Action string
	Seq    int
	Files  map[string]string
}
type SyncReply struct {
	Error    string
	Token    string
	Seq      int
	Files    map[string]string
	Writable []string
	Done     bool
}
