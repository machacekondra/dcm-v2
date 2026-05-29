package agent

type Config struct {
	ServerAddr      string
	Environment     string
	ServiceTypes    []string
	CredentialsFile string
}
