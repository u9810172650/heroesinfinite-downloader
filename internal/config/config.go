package config

import (
	"errors"
	"fmt"
	"text/template"
	"time"
)

//go:generate go run -a github.com/SR-G/argweave/cmd/weavedoc -type=Config -file=config.go -out=../../docs/CONFIG.md -title=Configuration
//go:generate go run -a github.com/SR-G/argweave/cmd/weavedoc -type=Config -file=config.go -edit=../../README.md -marker=weavedoc
//go:generate go run -a github.com/SR-G/argweave/cmd/weavehelp -type=Config -file=config.go -name=heroesinfinite-downloader -app-version=0.1.0 -edit=../../README.md

// Config contains runtime options resolved from flags, environment, and config files.
type Config struct {
	BaseURL        string        `arg:"long=base-url,env=HEROESINFINITE_BASE_URL,default=https://www.heroesinfinite.com,group=Site,help=Base URL of the site"`
	CookiesFile    string        `arg:"long=cookies-file,env=HEROESINFINITE_COOKIES_FILE,group=Authentication,help=Browser cookie export in Netscape or JSON format"`
	Cookie         string        `arg:"long=cookie,env=HEROESINFINITE_COOKIE,secret,group=Authentication,help=Raw Cookie header value"`
	Output         string        `arg:"short=o,long=output,env=HEROESINFINITE_OUTPUT,default=downloads,group=Download,help=Output directory"`
	FolderTemplate string        `arg:"long=folder-template,env=HEROESINFINITE_FOLDER_TEMPLATE,default=Heroes Infinite - {{if .YEAR_ISO}}{{.YEAR_ISO}} - {{end}}{{.TITLE}},group=Download,help=Go template for product folder names"`
	Products       []string      `arg:"short=p,long=product,group=Selection,help=Case-insensitive product title or URL substring; repeatable"`
	Items          []string      `arg:"short=i,long=item,group=Selection,help=Case-insensitive item title substring; repeatable"`
	List           bool          `arg:"short=l,long=list,group=Selection,help=List library products without opening them"`
	Force          bool          `arg:"long=force,group=Download,help=Download files again even when they already exist"`
	Concurrency    int           `arg:"short=j,long=concurrency,default=3,group=Download,help=Concurrent downloads"`
	Delay          time.Duration `arg:"long=delay,default=1s,group=Network,help=Minimum delay between requests to the site; not applied to its CDNs"`
	Jitter         time.Duration `arg:"long=jitter,default=250ms,group=Network,help=Random extra delay up to this duration"`
	Timeout        time.Duration `arg:"long=timeout,default=1m,group=Network,help=Longest wait without receiving any data; 0 for no limit"`
	Retries        int           `arg:"long=retries,default=3,group=Network,help=Retries on network errors and 429/5xx responses"`
	UserAgent      string        `arg:"long=user-agent,default=Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML\\, like Gecko) Chrome/155.0.0.0 Safari/537.36,group=Network,help=User-Agent header"`
	LogLevel       string        `arg:"long=log-level,env=HEROESINFINITE_LOG_LEVEL,default=info,group=Logging,help=Log level (trace\\, debug\\, info\\, warn\\, error)"`
}

// Validate implements argweave.Validator.
func (c *Config) Validate() []error {
	var errs []error
	if _, err := c.ParseFolderTemplate(); err != nil {
		errs = append(errs, err)
	}
	if c.CookiesFile == "" && c.Cookie == "" {
		errs = append(errs, errors.New("authentication required: set --cookies-file or --cookie"))
	}
	if c.List && len(c.Items) > 0 {
		errs = append(errs, errors.New("--item cannot be used with --list; --list only shows library products"))
	}
	if c.Concurrency < 1 {
		errs = append(errs, errors.New("--concurrency must be >= 1"))
	}
	if c.Retries < 0 {
		errs = append(errs, errors.New("--retries must be >= 0"))
	}
	if c.Delay < 0 || c.Jitter < 0 {
		errs = append(errs, errors.New("--delay and --jitter must be >= 0"))
	}
	if c.Timeout < 0 {
		errs = append(errs, errors.New("--timeout must be >= 0"))
	}
	return errs
}

func (c *Config) ParseFolderTemplate() (*template.Template, error) {
	parsed, err := template.New("folder").Option("missingkey=error").Parse(c.FolderTemplate)
	if err != nil {
		return nil, fmt.Errorf("invalid --folder-template: %w", err)
	}
	return parsed, nil
}
