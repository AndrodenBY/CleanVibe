package orphan

import "path/filepath"

// On Windows the path helpers are the real filepath functions, so behaviour is unchanged.
var (
	clean = filepath.Clean
	base  = filepath.Base
	rel   = filepath.Rel
)
