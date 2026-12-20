package routing

// .start addresses aren't available on Windows yet. They need a DNS policy rule,
// which has to be tried on a real PC alongside VPNs and other DNS tools first.
// Until then, projects open from the app and the command line.

const Supported = false

func Enabled() bool   { return false }
func Available() bool { return false }
func Installed() bool { return false }
