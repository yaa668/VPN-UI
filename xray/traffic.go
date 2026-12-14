package xray

type Traffic struct {
	IsInbound bool
	Tag       string
	Up        int64
	Down      int64
}

 
// UserTraffic is a cumulative Xray per-user traffic counter.
type UserTraffic struct {
	Email string
	Up    int64
	Down  int64
}
