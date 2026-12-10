// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package lpsrv

// Import packages
import (
	"errors"  // Import the errors package for constructing option validation errors.
	"math"    // Import the math package for overflow checks on derived timeout durations.
	"strings" // Import the strings package for trimming server names.
	"time"    // Import the time package for server timeout durations.

	"github.com/thorsphere/tserr" // Import the tserr package for structured error construction.
)

// The following constants define the Cloud Run HTTP server defaults and timeout budgets.
const (
	defaultPort               = "8080"           // The fallback listen port when the PORT environment variable is unset.
	defaultServerName         = "Server"         // The default server display name written in startup logs.
	defaultReadHeaderTimeout  = 5 * time.Second  // The default maximum duration for reading HTTP request headers.
	defaultReadTimeout        = 15 * time.Second // The default maximum duration for reading the entire HTTP request.
	defaultRequestTimeout     = 30 * time.Second // The default handler request budget from which WriteTimeout is derived.
	defaultWriteTimeoutBuffer = 15 * time.Second // The default safety margin added above RequestTimeout to derive WriteTimeout.
	defaultIdleTimeout        = 60 * time.Second // The default maximum duration to keep idle keep-alive connections open.
	defaultShutdownTimeout    = 8 * time.Second  // The default deadline for draining in-flight requests on shutdown.
)

// serverConfig holds the resolved HTTP server settings and timeout budgets. The
// zero value is not usable directly; construct defaults with defaultConfig.
type serverConfig struct {
	name               string        // The human-readable server name written in lifecycle log messages.
	readHeaderTimeout  time.Duration // The maximum duration allowed to read request headers.
	readTimeout        time.Duration // The maximum duration allowed to read the full request.
	requestTimeout     time.Duration // The per-request handler budget used to derive WriteTimeout.
	writeTimeoutBuffer time.Duration // The grace buffer added to requestTimeout to compute WriteTimeout.
	idleTimeout        time.Duration // The maximum duration idle keep-alive connections remain open.
	shutdownTimeout    time.Duration // The maximum duration allowed for graceful server shutdown.
}

// Option configures HTTP server settings and timeout budgets for NewHTTPServer,
// Run, and RunContext. Nil options are ignored. The last valid option for a
// setting wins, but an invalid option fails configuration immediately. Overflow
// of the derived WriteTimeout is checked against the final timeout values.
type Option func(*serverConfig) error

// defaultConfig returns a serverConfig populated with the package default server
// name and Cloud Run timeout budgets.
func defaultConfig() *serverConfig {
	// Construct and return the default server configuration.
	return &serverConfig{
		name:               defaultServerName,
		readHeaderTimeout:  defaultReadHeaderTimeout,
		readTimeout:        defaultReadTimeout,
		requestTimeout:     defaultRequestTimeout,
		writeTimeoutBuffer: defaultWriteTimeoutBuffer,
		idleTimeout:        defaultIdleTimeout,
		shutdownTimeout:    defaultShutdownTimeout,
	}
}

// positiveDurationOption returns an Option that sets the duration selected by
// field to d, rejecting nonpositive values with an error identifying setting.
func positiveDurationOption(setting string, d time.Duration, field func(*serverConfig) *time.Duration) Option {
	// Apply the duration only after validation.
	return func(cfg *serverConfig) error {
		// Reject zero and negative durations.
		if d <= 0 {
			// Identify the invalid setting in the configuration error.
			return tserr.Op(&tserr.OpArgs{
				Op:  "configure server",
				Fn:  setting,
				Err: errors.New("duration must be positive"),
			})
		}
		// Store the validated duration in the selected field.
		*field(cfg) = d
		// Return nil to indicate success.
		return nil
	}
}

// resolveConfig returns a validated serverConfig built by applying opts to the
// package defaults, or an error if any option fails validation or the derived
// WriteTimeout overflows time.Duration.
func resolveConfig(opts ...Option) (*serverConfig, error) {
	// Start from the package default server settings.
	cfg := defaultConfig()
	// Apply each caller-supplied option in order.
	for _, opt := range opts {
		// Skip nil Option values defensively.
		if opt == nil {
			// Continue to the next option.
			continue
		}
		// Apply the option and propagate any validation error.
		if err := opt(cfg); err != nil {
			// Return nil config and the option validation error.
			return nil, err
		}
	}
	// Guard against integer overflow when adding writeTimeoutBuffer to requestTimeout.
	if cfg.requestTimeout > math.MaxInt64-cfg.writeTimeoutBuffer {
		// Return an error rather than wrapping WriteTimeout into a negative duration.
		return nil, tserr.Op(&tserr.OpArgs{
			Op:  "configure server",
			Fn:  "WriteTimeout",
			Err: errors.New("request timeout and write timeout buffer overflow time.Duration"),
		})
	}
	// Return the validated server configuration and nil error.
	return cfg, nil
}

// WithName returns an Option that sets the display name used in Run and
// RunContext startup logs. The option trims surrounding whitespace and rejects
// blank names.
func WithName(name string) Option {
	// Return a closure that validates and applies name.
	return func(cfg *serverConfig) error {
		// Trim surrounding whitespace from the supplied server name.
		trimmed := strings.TrimSpace(name)
		// Reject empty or whitespace-only server names.
		if trimmed == "" {
			// Return an empty-name error when name is blank.
			return tserr.Empty("server name")
		}
		// Store the validated server display name.
		cfg.name = trimmed
		// Return nil to indicate success.
		return nil
	}
}

// WithReadHeaderTimeout returns an Option that sets the maximum duration for
// reading HTTP request headers to d. The option rejects nonpositive durations.
func WithReadHeaderTimeout(d time.Duration) Option {
	// Construct the validated header read timeout option.
	return positiveDurationOption("ReadHeaderTimeout", d, func(cfg *serverConfig) *time.Duration {
		// Select the header read timeout field.
		return &cfg.readHeaderTimeout
	})
}

// WithReadTimeout returns an Option that sets the maximum duration for reading
// an entire HTTP request to d. The option rejects nonpositive durations.
func WithReadTimeout(d time.Duration) Option {
	// Construct the validated request read timeout option.
	return positiveDurationOption("ReadTimeout", d, func(cfg *serverConfig) *time.Duration {
		// Select the request read timeout field.
		return &cfg.readTimeout
	})
}

// WithRequestTimeout returns an Option that sets the request context timeout to d
// and uses d to derive the server's WriteTimeout. The option rejects nonpositive
// durations. An earlier incoming deadline is preserved, and handlers must observe
// context cancellation to stop work when the deadline expires.
func WithRequestTimeout(d time.Duration) Option {
	// Construct the validated request timeout option.
	return positiveDurationOption("RequestTimeout", d, func(cfg *serverConfig) *time.Duration {
		// Select the request timeout field.
		return &cfg.requestTimeout
	})
}

// WithWriteTimeoutBuffer returns an Option that adds d to the request timeout
// to derive the server's WriteTimeout. The option rejects nonpositive durations.
func WithWriteTimeoutBuffer(d time.Duration) Option {
	// Construct the validated write timeout buffer option.
	return positiveDurationOption("WriteTimeoutBuffer", d, func(cfg *serverConfig) *time.Duration {
		// Select the write timeout buffer field.
		return &cfg.writeTimeoutBuffer
	})
}

// WithIdleTimeout returns an Option that sets the maximum duration to keep idle
// keep-alive connections open to d. The option rejects nonpositive durations.
func WithIdleTimeout(d time.Duration) Option {
	// Construct the validated idle timeout option.
	return positiveDurationOption("IdleTimeout", d, func(cfg *serverConfig) *time.Duration {
		// Select the idle timeout field.
		return &cfg.idleTimeout
	})
}

// WithShutdownTimeout returns an Option that sets the graceful shutdown drain
// deadline for Run and RunContext to d. The option rejects nonpositive durations.
func WithShutdownTimeout(d time.Duration) Option {
	// Construct the validated graceful shutdown timeout option.
	return positiveDurationOption("ShutdownTimeout", d, func(cfg *serverConfig) *time.Duration {
		// Select the graceful shutdown timeout field.
		return &cfg.shutdownTimeout
	})
}
