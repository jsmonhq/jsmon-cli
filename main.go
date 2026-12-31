package jsmoncli

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/jsmonhq/jsmon-cli/v2/api"
	"github.com/jsmonhq/jsmon-cli/v2/config"
	"github.com/jsmonhq/jsmon-cli/v2/handlers"
)

var allowedScanExtensions = map[string]bool{
	"html":  true,
	"php":   true,
	"txt":   true,
	"js":    true,
	"xml":   true,
	"json":  true,
	"map":   true,
	"xhtml": true,
	"aspx":  true,
}

func Main() {
	// Store original args
	originalArgs := make([]string, len(os.Args))
	copy(originalArgs, os.Args)

	// Check for -up flag early (manual update check)
	updateFlagProvided := false
	for _, arg := range originalArgs {
		if arg == "-up" || arg == "--update" {
			updateFlagProvided = true
			break
		}
	}

	// If -up flag is provided, check for updates and exit
	if updateFlagProvided {
		checkAndUpdateCLI()
		os.Exit(0)
	}

	// Check for -duc flag early (disable update check)
	disableUpdateCheck := false
	for _, arg := range originalArgs {
		if arg == "-duc" || arg == "--disable-update-check" {
			disableUpdateCheck = true
			break
		}
	}

	// Check for updates unless disabled
	if !disableUpdateCheck {
		checkForUpdate()
	}

	// Parse headers from command line arguments first (before flag.Parse)
	// This extracts -H flags and removes them from os.Args so flag.Parse() doesn't see them
	headers, filteredArgs := parseHeadersAndFilterArgs()

	// Extract custom flags and their values before flag.Parse() to prevent them from consuming -wksp
	urlsFlagProvided := false
	urlsValue := ""
	domainsFlagProvided := false
	domainsValue := ""
	filesFlagProvided := false
	filesValue := ""
	secretsFlagProvided := false
	secretsValue := ""
	reconFlagProvided := false
	reconValue := ""
	rsearchFlagProvided := false
	rsearchValue := ""
	filtersFlagProvided := false
	filtersValue := ""
	issuesFlagProvided := false
	issuesValue := ""

	// First, check originalArgs to find custom flags and their values
	for i, arg := range originalArgs {
		if arg == "--urls" {
			urlsFlagProvided = true
			// Check if next argument is a value (contains "page=" or "limit=")
			if i+1 < len(originalArgs) && (strings.Contains(originalArgs[i+1], "page=") || strings.Contains(originalArgs[i+1], "limit=")) {
				urlsValue = originalArgs[i+1]
			}
		}
		if arg == "--domains" {
			domainsFlagProvided = true
			// Check if next argument is a value (contains "page=" or "limit=")
			if i+1 < len(originalArgs) && (strings.Contains(originalArgs[i+1], "page=") || strings.Contains(originalArgs[i+1], "limit=")) {
				domainsValue = originalArgs[i+1]
			}
		}
		if arg == "--files" {
			filesFlagProvided = true
			// Check if next argument is a value (contains "page=" or "limit=")
			if i+1 < len(originalArgs) && (strings.Contains(originalArgs[i+1], "page=") || strings.Contains(originalArgs[i+1], "limit=")) {
				filesValue = originalArgs[i+1]
			}
		}
		if arg == "-secrets" {
			secretsFlagProvided = true
			if i+1 < len(originalArgs) && looksLikeKeyValueArg(originalArgs[i+1]) {
				secretsValue = originalArgs[i+1]
			}
		}
		if arg == "-recon" {
			reconFlagProvided = true
			// Check if next argument is a value (contains "field=" and "page=")
			if i+1 < len(originalArgs) {
				reconValue = originalArgs[i+1]
			}
		}
		if arg == "-rsearch" {
			rsearchFlagProvided = true
			// Check if next argument is a value (contains "=")
			if i+1 < len(originalArgs) {
				rsearchValue = originalArgs[i+1]
				// If the value contains newlines or special characters, it might be split across multiple args
				// Check if we need to join more arguments
				if strings.Contains(rsearchValue, "=") && !strings.Contains(rsearchValue, "\"") {
					// Value might continue in subsequent args if it contains spaces/newlines
					// For now, just use the next arg as-is
				}
			}
		}
		if arg == "-filters" {
			filtersFlagProvided = true
			// Check if next argument is a value (contains "fieldname=" and optionally "page=")
			if i+1 < len(originalArgs) {
				filtersValue = originalArgs[i+1]
			}
		}
		if arg == "-issues" {
			issuesFlagProvided = true
			if i+1 < len(originalArgs) && looksLikeKeyValueArg(originalArgs[i+1]) {
				issuesValue = originalArgs[i+1]
			}
		}
	}

	// Now build newFilteredArgs without --scannedurls, --domains and their page= values
	// Check if filteredArgs is empty (no arguments provided)
	if len(filteredArgs) == 0 {
		// No arguments - show help (logo will be shown in showUsage if not silent)
		showUsage()
		os.Exit(0)
	}
	// filteredArgs doesn't include program name, so we start with an empty slice
	newFilteredArgs := []string{}

	for i := 0; i < len(filteredArgs); i++ {
		arg := filteredArgs[i]
		if arg == "--urls" {
			// Skip --urls flag
			// Also skip the next arg if it contains page= or limit=
			if i+1 < len(filteredArgs) && (strings.Contains(filteredArgs[i+1], "page=") || strings.Contains(filteredArgs[i+1], "limit=")) {
				i++ // Skip the page=/limit= value
			}
			continue
		}
		if arg == "--domains" {
			// Skip --domains flag
			// Also skip the next arg if it contains page= or limit=
			if i+1 < len(filteredArgs) && (strings.Contains(filteredArgs[i+1], "page=") || strings.Contains(filteredArgs[i+1], "limit=")) {
				i++ // Skip the page=/limit= value
			}
			continue
		}
		if arg == "--files" {
			// Skip --files flag
			// Also skip the next arg if it contains page= or limit=
			if i+1 < len(filteredArgs) && (strings.Contains(filteredArgs[i+1], "page=") || strings.Contains(filteredArgs[i+1], "limit=")) {
				i++ // Skip the page=/limit= value
			}
			continue
		}
		if arg == "-secrets" {
			// Skip -secrets flag and its optional key=value argument string
			if i+1 < len(filteredArgs) && looksLikeKeyValueArg(filteredArgs[i+1]) {
				i++
			}
			continue
		}
		if arg == "-recon" {
			// Skip -recon flag
			// Also skip the next arg if it contains "field=" (the value is in quotes, so it's a single arg)
			if i+1 < len(filteredArgs) && strings.Contains(filteredArgs[i+1], "field=") {
				i++ // Skip the field=... page=... value
			}
			continue
		}
		if arg == "-rsearch" {
			// Skip -rsearch flag
			// Also skip the next arg if it contains "=" (the value is in quotes, so it's a single arg)
			if i+1 < len(filteredArgs) && strings.Contains(filteredArgs[i+1], "=") {
				i++ // Skip the field=value
			}
			continue
		}
		if arg == "-filters" {
			// Skip -filters flag
			// Also skip the next arg if it contains "=" (the value is in quotes, so it's a single arg)
			// Format: "fieldname=keyword" or "fieldname=keyword page=1"
			if i+1 < len(filteredArgs) && strings.Contains(filteredArgs[i+1], "=") {
				i++ // Skip the fieldname=... page=... value
			}
			continue
		}
		if arg == "-issues" {
			// Skip -issues flag and its optional key=value argument string
			if i+1 < len(filteredArgs) && looksLikeKeyValueArg(filteredArgs[i+1]) {
				i++
			}
			continue
		}
		// Skip page=/limit= value if it's not immediately after --urls, --domains, or --files (shouldn't happen, but just in case)
		if (strings.Contains(arg, "page=") || strings.Contains(arg, "limit=")) && (urlsFlagProvided || domainsFlagProvided || filesFlagProvided) {
			continue
		}
		if looksLikeKeyValueArg(arg) && secretsFlagProvided {
			continue
		}
		// Skip field=... page=... value if it's not immediately after -recon (shouldn't happen, but just in case)
		if strings.Contains(arg, "field=") && reconFlagProvided {
			continue
		}
		// Skip fieldname=... page=... value if it's not immediately after -filters (shouldn't happen, but just in case)
		if strings.Contains(arg, "fieldname=") && filtersFlagProvided {
			continue
		}
		newFilteredArgs = append(newFilteredArgs, arg)
	}

	// Temporarily replace os.Args with filtered version for flag.Parse()
	// Include program name + filtered args
	os.Args = append([]string{originalArgs[0]}, newFilteredArgs...)
	defer func() { os.Args = originalArgs }()

	// Define flags
	urlFlag := flag.String("u", "", "Input URL to scan")
	domainFlag := flag.String("d", "", "Input domain to scan")
	codeScanFlag := flag.String("cs", "", "Input source code file to scan")
	codeScanFlagAlt := flag.String("code-scan", "", "Input source code file to scan")
	fileFlag := flag.String("f", "", "Input file of URLs to scan (one URL per line)")
	createWorkspaceFlag := flag.String("cw", "", "Create a new workspace (use --create-workspace as alternative)")
	createWorkspaceFlagAlt := flag.String("create-workspace", "", "Create a new workspace")
	apiKeyFlag := flag.String("key", "", "Jsmon API key (or set in ~/.jsmon/credentials)")
	workspaceIDFlag := flag.String("wksp", "", "Workspace ID (or set in ~/.jsmon/credentials)")
	depthFlag := flag.Int("depth", 0, "Optional scan depth for domain scans (1-4)")
	depthFlagAlt := flag.Int("scan-depth", 0, "Optional scan depth for domain scans (1-4)")
	wafBypassFlag := flag.Bool("wafbypass", false, "Enable WAF bypass for URL, domain, and file scans")
	wafBypassFlagAlt := flag.Bool("waf-bypass", false, "Enable WAF bypass for URL, domain, and file scans")
	keywordsFlag := flag.String("keywords", "", "Comma-separated domain scan keywords")
	keywordsFlagAlt := flag.String("scan-keywords", "", "Comma-separated domain scan keywords")
	extensionsFlag := flag.String("extensions", "", "Comma-separated domain scan extensions")
	extensionsFlagAlt := flag.String("scan-extensions", "", "Comma-separated domain scan extensions")
	countFlag := flag.Bool("count", false, "Show count analysis for the workspace")
	runIDFlag := flag.String("runId", "", "Run ID for count analysis (optional)")
	workspacesFlag := flag.Bool("workspaces", false, "List all workspaces")
	_ = flag.Bool("silent", false, "Suppress logo output") // Flag is checked in showUsage()
	_ = flag.Bool("duc", false, "Disable automatic update check on startup")
	_ = flag.Bool("disable-update-check", false, "Disable automatic update check on startup")
	helpFlag := flag.Bool("h", false, "Show help message")
	helpFlagAlt := flag.Bool("help", false, "Show help message")

	// Check if silent flag is in args before parsing
	silentInArgs := false
	for _, arg := range originalArgs {
		if arg == "-silent" {
			silentInArgs = true
			break
		}
	}

	// Set custom usage function to show our custom help menu
	flag.Usage = func() {
		// Don't print logo here - showUsage() will handle it
		showUsage()
	}

	flag.Parse()

	// Check if help flag is set
	showHelp := *helpFlag || *helpFlagAlt

	// Handle help flag (showUsage will handle logo printing)
	if showHelp {
		showUsage()
		os.Exit(0)
	}

	// Show logo for regular commands unless silent flag is set (to stderr so it doesn't interfere with stdout output)
	// silentInArgs was already checked earlier, so reuse it
	if !silentInArgs {
		fmt.Fprint(os.Stderr, LogoColor)
	}

	// Get API key: flag > credentials file > env var
	apiKey := *apiKeyFlag
	if apiKey == "" {
		// Try to read from credentials file
		credAPIKey, err := config.ReadCredentials()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: Could not read credentials file: %v\n", err)
		}
		if credAPIKey != "" {
			apiKey = credAPIKey
		}
	}
	if apiKey == "" {
		apiKey = os.Getenv("JSMON_API_KEY")
	}

	// Get workspace ID: flag > env var (must be provided, not in credentials file)
	workspaceID := *workspaceIDFlag
	if workspaceID == "" {
		workspaceID = os.Getenv("JSMON_WORKSPACE_ID")
	}

	// Handle create workspace flag (check both -cw and --create-workspace)
	workspaceName := *createWorkspaceFlag
	if workspaceName == "" {
		workspaceName = *createWorkspaceFlagAlt
	}
	codeScanPath := *codeScanFlag
	if codeScanPath == "" {
		codeScanPath = *codeScanFlagAlt
	}
	scanDepth := *depthFlag
	if scanDepth == 0 {
		scanDepth = *depthFlagAlt
	}
	if scanDepth != 0 && (scanDepth < 1 || scanDepth > 4) {
		fmt.Fprintf(os.Stderr, "Error: Scan depth must be between 1 and 4. Use -depth <1..4> or -scan-depth <1..4>\n")
		os.Exit(1)
	}
	wafBypass := *wafBypassFlag || *wafBypassFlagAlt
	keywordsRaw := strings.TrimSpace(*keywordsFlag)
	if keywordsRaw == "" {
		keywordsRaw = strings.TrimSpace(*keywordsFlagAlt)
	}
	extensionsRaw := strings.TrimSpace(*extensionsFlag)
	if extensionsRaw == "" {
		extensionsRaw = strings.TrimSpace(*extensionsFlagAlt)
	}
	keywords := parseCSVValues(keywordsRaw)
	extensions := parseScanExtensions(extensionsRaw)
	if invalidExtensions := invalidScanExtensions(extensions); len(invalidExtensions) > 0 {
		fmt.Fprintf(os.Stderr, "Error: Unsupported scan extension(s): %s. Allowed extensions: html, php, txt, js, xml, json, map, xhtml, aspx\n", strings.Join(invalidExtensions, ", "))
		os.Exit(1)
	}

	// Route to appropriate handler
	if urlsFlagProvided {
		// Fetch scanned URLs
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		// Parse page and limit parameters (format: "page=<number> limit=<number>"), default to page=1 and limit=100 if not provided
		page := 1
		limit := 100
		if urlsValue != "" {
			parts := strings.Fields(urlsValue)
			for _, part := range parts {
				if strings.HasPrefix(part, "page=") {
					pageStr := strings.TrimPrefix(part, "page=")
					if parsedPage, err := strconv.Atoi(pageStr); err == nil && parsedPage > 0 {
						page = parsedPage
					} else {
						fmt.Fprintf(os.Stderr, "Error: Invalid page number format. Use --urls \"page=<number>\" (e.g., --urls \"page=2\")\n\n")
						showUsage()
						os.Exit(1)
					}
				} else if strings.HasPrefix(part, "limit=") {
					limitStr := strings.TrimPrefix(part, "limit=")
					if parsedLimit, err := strconv.Atoi(limitStr); err == nil && parsedLimit > 0 {
						limit = parsedLimit
					} else {
						fmt.Fprintf(os.Stderr, "Error: Invalid limit format. Use --urls \"limit=<number>\" (e.g., --urls \"limit=50\")\n\n")
						showUsage()
						os.Exit(1)
					}
				}
			}
		}
		handlers.HandleJSURLs(workspaceID, apiKey, headers, page, "", "", "", limit)
	} else if domainsFlagProvided {
		// Fetch domain scans
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		// Parse page and limit parameters (format: "page=<number> limit=<number>"), default to page=1 and limit=100 if not provided
		page := 1
		limit := 100
		if domainsValue != "" {
			parts := strings.Fields(domainsValue)
			for _, part := range parts {
				if strings.HasPrefix(part, "page=") {
					pageStr := strings.TrimPrefix(part, "page=")
					if parsedPage, err := strconv.Atoi(pageStr); err == nil && parsedPage > 0 {
						page = parsedPage
					} else {
						fmt.Fprintf(os.Stderr, "Error: Invalid page number format. Use --domains \"page=<number>\" (e.g., --domains \"page=2\")\n\n")
						showUsage()
						os.Exit(1)
					}
				} else if strings.HasPrefix(part, "limit=") {
					limitStr := strings.TrimPrefix(part, "limit=")
					if parsedLimit, err := strconv.Atoi(limitStr); err == nil && parsedLimit > 0 {
						limit = parsedLimit
					} else {
						fmt.Fprintf(os.Stderr, "Error: Invalid limit format. Use --domains \"limit=<number>\" (e.g., --domains \"limit=50\")\n\n")
						showUsage()
						os.Exit(1)
					}
				}
			}
		}
		handlers.HandleDomains(workspaceID, apiKey, headers, page, "", "", "", "", "", "", fmt.Sprintf("%d", limit), "")
	} else if filesFlagProvided {
		// Fetch file scans
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		// Parse page and limit parameters (format: "page=<number> limit=<number>"), default to page=1 and limit=100 if not provided
		page := 1
		limit := 100
		if filesValue != "" {
			parts := strings.Fields(filesValue)
			for _, part := range parts {
				if strings.HasPrefix(part, "page=") {
					pageStr := strings.TrimPrefix(part, "page=")
					if parsedPage, err := strconv.Atoi(pageStr); err == nil && parsedPage > 0 {
						page = parsedPage
					} else {
						fmt.Fprintf(os.Stderr, "Error: Invalid page number format. Use --files \"page=<number>\" (e.g., --files \"page=2\")\n\n")
						showUsage()
						os.Exit(1)
					}
				} else if strings.HasPrefix(part, "limit=") {
					limitStr := strings.TrimPrefix(part, "limit=")
					if parsedLimit, err := strconv.Atoi(limitStr); err == nil && parsedLimit > 0 {
						limit = parsedLimit
					} else {
						fmt.Fprintf(os.Stderr, "Error: Invalid limit format. Use --files \"limit=<number>\" (e.g., --files \"limit=50\")\n\n")
						showUsage()
						os.Exit(1)
					}
				}
			}
		}
		handlers.HandleFileScans(workspaceID, apiKey, headers, page, "", "", "", "", "", "", fmt.Sprintf("%d", limit), "")
	} else if secretsFlagProvided {
		// Fetch secrets
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		page, secretsOptions, err := parseSecretsOptions(secretsValue)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n\n", err)
			showUsage()
			os.Exit(1)
		}
		handlers.HandleSecrets(workspaceID, apiKey, headers, page, secretsOptions)
	} else if reconFlagProvided {
		// Check if field parameter is provided
		if reconValue == "" {
			fmt.Fprintf(os.Stderr, "Error: Field name is required. Use -recon \"field=<name>\" or -recon \"field=<name> page=<number>\" (e.g., -recon \"field=emails\" or -recon \"field=emails page=3\")\n\n")
			showUsage()
			os.Exit(1)
		}

		// Parse field, page, and limit from reconValue (format: "field=emails page=3 limit=50" or just "field=emails")
		field := ""
		page := 1
		limit := 100 // Default limit
		reconOptions := api.IntelligenceQueryOptions{}

		parsedOptions := parseKeyValueOptions(reconValue)
		field = parsedOptions["field"]
		if value := parsedOptions["page"]; value != "" {
			parsedPage, err := parsePositiveInt(value, "page")
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: Invalid page number format. Use -recon \"field=<name> page=<number>\" (e.g., -recon \"field=emails page=3\")\n\n")
				showUsage()
				os.Exit(1)
			}
			page = parsedPage
		}
		if value := parsedOptions["limit"]; value != "" {
			parsedLimit, err := parsePositiveInt(value, "limit")
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: Invalid limit format. Use -recon \"field=<name> limit=<number>\" (e.g., -recon \"field=emails limit=50\")\n\n")
				showUsage()
				os.Exit(1)
			}
			limit = parsedLimit
		}
		reconOptions.RunID = parsedOptions["runid"]
		reconOptions.Version = parsedOptions["version"]
		reconOptions.Search = parsedOptions["search"]
		reconOptions.Status = parsedOptions["status"]

		if field == "" {
			fmt.Fprintf(os.Stderr, "Error: Field name is required. Use -recon \"field=<name>\" or -recon \"field=<name> page=<number>\" (e.g., -recon \"field=emails\" or -recon \"field=emails page=3\")\n\n")
			showUsage()
			os.Exit(1)
		}

		// Fetch reconnaissance data
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		if reconOptions.Version != "" && reconOptions.RunID == "" {
			fmt.Fprintf(os.Stderr, "Error: version requires runId. Use -recon \"field=<name> runId=<id> version=<number>\"\n\n")
			showUsage()
			os.Exit(1)
		}
		handlers.HandleJSIntelligence(workspaceID, apiKey, headers, field, page, limit, reconOptions)
	} else if rsearchFlagProvided {
		// Perform reverse search
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		if rsearchValue == "" {
			fmt.Fprintf(os.Stderr, "Error: Field and value are required. Use -rsearch \"<field>=<value>\" (e.g., -rsearch \"apipaths=@azure/msal-browser\")\n\n")
			showUsage()
			os.Exit(1)
		}

		// Parse field and value from rsearchValue (format: "field=value")
		parts := strings.SplitN(rsearchValue, "=", 2)
		if len(parts) != 2 {
			fmt.Fprintf(os.Stderr, "Error: Invalid format. Use -rsearch \"<field>=<value>\" (e.g., -rsearch \"apipaths=@azure/msal-browser\")\n\n")
			showUsage()
			os.Exit(1)
		}

		field := strings.TrimSpace(parts[0])
		searchValue := strings.TrimSpace(parts[1])

		if field == "" || searchValue == "" {
			fmt.Fprintf(os.Stderr, "Error: Field and value cannot be empty. Use -rsearch \"<field>=<value>\" (e.g., -rsearch \"apipaths=@azure/msal-browser\")\n\n")
			showUsage()
			os.Exit(1)
		}

		handlers.HandleReverseSearch(workspaceID, apiKey, headers, field, searchValue)
	} else if filtersFlagProvided {
		// Perform filter search
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		if filtersValue == "" {
			fmt.Fprintf(os.Stderr, "Error: Field name and keyword are required. Use -filters \"fieldname=<keyword>\" or -filters \"fieldname=<keyword> page=<number>\" (e.g., -filters \"urls=github.com\" or -filters \"urls=github.com page=2\")\n\n")
			showUsage()
			os.Exit(1)
		}

		// Parse fieldname, keyword, page, and limit from filtersValue (format: "urls=github.com page=1 limit=50" or "urls=github.com")
		parts := strings.Fields(filtersValue)
		fieldname := ""
		keyword := ""
		page := 1
		limit := 100 // Default limit
		filterOptions := api.IntelligenceQueryOptions{}

		for _, part := range parts {
			if strings.HasPrefix(part, "page=") {
				pageStr := strings.TrimPrefix(part, "page=")
				if parsedPage, err := strconv.Atoi(pageStr); err == nil && parsedPage > 0 {
					page = parsedPage
				} else {
					fmt.Fprintf(os.Stderr, "Error: Invalid page number format. Use -filters \"fieldname=<keyword> page=<number>\" (e.g., -filters \"urls=github.com page=2\")\n\n")
					showUsage()
					os.Exit(1)
				}
			} else if strings.HasPrefix(part, "limit=") {
				limitStr := strings.TrimPrefix(part, "limit=")
				if parsedLimit, err := strconv.Atoi(limitStr); err == nil && parsedLimit > 0 {
					limit = parsedLimit
				} else {
					fmt.Fprintf(os.Stderr, "Error: Invalid limit format. Use -filters \"fieldname=<keyword> limit=<number>\" (e.g., -filters \"urls=github.com limit=50\")\n\n")
					showUsage()
					os.Exit(1)
				}
			} else if strings.Contains(part, "=") {
				// This should be fieldname=keyword
				fieldParts := strings.SplitN(part, "=", 2)
				if len(fieldParts) == 2 {
					key := strings.TrimSpace(fieldParts[0])
					value := strings.TrimSpace(fieldParts[1])
					switch strings.ToLower(key) {
					case "runid":
						filterOptions.RunID = value
					case "version":
						filterOptions.Version = value
					case "status":
						filterOptions.Status = value
					default:
						if fieldname == "" {
							fieldname = key
							keyword = value
						}
					}
				}
			}
		}

		if fieldname == "" || keyword == "" {
			fmt.Fprintf(os.Stderr, "Error: Field name and keyword are required. Use -filters \"fieldname=<keyword>\" or -filters \"fieldname=<keyword> page=<number>\" (e.g., -filters \"urls=github.com\" or -filters \"urls=github.com page=2\")\n\n")
			showUsage()
			os.Exit(1)
		}

		// Validate allowed fields
		allowedFields := map[string]bool{
			"jsurls":       true,
			"apipaths":     true,
			"urls":         true,
			"emails":       true,
			"gqlqueries":   true,
			"gqlmutations": true,
			"gqlmutaions":  true,
			"sqlfragments": true,
			"param":        true,
		}

		if !allowedFields[strings.ToLower(fieldname)] {
			fmt.Fprintf(os.Stderr, "Error: Invalid field name. Allowed fields: jsurls, apiPaths, urls, emails, gqlQueries, gqlMutations, gqlMutaions, sqlFragments, param\n\n")
			showUsage()
			os.Exit(1)
		}

		if filterOptions.Version != "" && filterOptions.RunID == "" {
			fmt.Fprintf(os.Stderr, "Error: version requires runId. Use -filters \"<field>=<keyword> runId=<id> version=<number>\"\n\n")
			showUsage()
			os.Exit(1)
		}

		handlers.HandleFilter(workspaceID, apiKey, headers, fieldname, keyword, page, limit, filterOptions)
	} else if issuesFlagProvided {
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		issueOptions, err := parseIssuesOptions(issuesValue)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n\n", err)
			showUsage()
			os.Exit(1)
		}
		handlers.HandleIssues(workspaceID, apiKey, headers, issueOptions)
	} else if *workspacesFlag {
		// List all workspaces
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		handlers.HandleWorkspaces(apiKey, headers)
	} else if *countFlag {
		// Show count analysis
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		handlers.HandleCount(workspaceID, apiKey, headers, *runIDFlag)
	} else if workspaceName != "" {
		// Create workspace
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		handlers.HandleCreateWorkspace(workspaceName, apiKey, headers)
	} else if *urlFlag != "" {
		// URL upload
		if scanDepth != 0 || len(keywords) > 0 || len(extensions) > 0 {
			fmt.Fprintf(os.Stderr, "Error: -depth, -keywords, and -extensions are only supported with domain scans (-d)\n")
			os.Exit(1)
		}
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		handlers.HandleURLUpload(*urlFlag, workspaceID, apiKey, headers, api.ScanSubmitOptions{
			RunID:     strings.TrimSpace(*runIDFlag),
			WAFBypass: wafBypass,
		})
	} else if *domainFlag != "" {
		// Domain scanning
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		handlers.HandleDomainScan(*domainFlag, workspaceID, apiKey, headers, api.ScanSubmitOptions{
			RunID:      strings.TrimSpace(*runIDFlag),
			ScanDepth:  scanDepth,
			WAFBypass:  wafBypass,
			Keywords:   keywords,
			Extensions: extensions,
		})
	} else if codeScanPath != "" {
		// Source code scan
		if scanDepth != 0 || len(keywords) > 0 || len(extensions) > 0 || wafBypass {
			fmt.Fprintf(os.Stderr, "Error: Advanced scan flags are not supported with code scans (-cs or -code-scan)\n")
			os.Exit(1)
		}
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		handlers.HandleCodeScan(codeScanPath, workspaceID, apiKey, headers, strings.TrimSpace(*runIDFlag))
	} else if *fileFlag != "" {
		// File upload
		if scanDepth != 0 || len(keywords) > 0 || len(extensions) > 0 {
			fmt.Fprintf(os.Stderr, "Error: -depth, -keywords, and -extensions are only supported with domain scans (-d)\n")
			os.Exit(1)
		}
		if apiKey == "" {
			fmt.Fprintf(os.Stderr, "Error: API key is required. Use -key flag, add to ~/.jsmon/credentials, or set JSMON_API_KEY environment variable\n")
			os.Exit(1)
		}
		if workspaceID == "" {
			fmt.Fprintf(os.Stderr, "Error: Workspace ID is required. Use -wksp flag or set JSMON_WORKSPACE_ID environment variable\n")
			os.Exit(1)
		}
		handlers.HandleFileUpload(*fileFlag, workspaceID, apiKey, headers, api.ScanSubmitOptions{
			RunID:     strings.TrimSpace(*runIDFlag),
			WAFBypass: wafBypass,
		})
	} else {
		// No valid flag provided - show usage (showUsage will handle logo printing)
		showUsage()
		os.Exit(1)
	}
}

func showUsage() {
	// Check if -silent is in os.Args
	silentInArgs := false
	for _, arg := range os.Args {
		if arg == "-silent" {
			silentInArgs = true
			break
		}
	}

	// Show logo unless silent flag is set
	if !silentInArgs {
		fmt.Fprint(os.Stderr, LogoColor)
	}

	fmt.Fprintf(os.Stderr, "\nUsage: jsmon [OPTIONS]\n\n")

	fmt.Fprintf(os.Stderr, "Input:\n")
	fmt.Fprintf(os.Stderr, "  -u <input>                                  Input URL to scan\n")
	fmt.Fprintf(os.Stderr, "  -d <input>                                  Input domain to scan\n")
	fmt.Fprintf(os.Stderr, "  -cs <input> | -code-scan <input>            Input source code file to scan\n")
	fmt.Fprintf(os.Stderr, "  -f <input>                                  Upload a URL list file for server-side file scan\n")
	fmt.Fprintf(os.Stderr, "  -cw <input> | --create-workspace <input>    Create a new workspace\n\n")

	fmt.Fprintf(os.Stderr, "Configuration:\n")
	fmt.Fprintf(os.Stderr, "  -key <input>                                API key (or add the API key to ~/.jsmon/credentials)\n")
	fmt.Fprintf(os.Stderr, "                                              Visit: https://app.jsmon.sh/settings\n")
	fmt.Fprintf(os.Stderr, "  -wksp <wksp id>                             Workspace ID to scan the target\n")
	fmt.Fprintf(os.Stderr, "  -runId <id>                                 Existing run ID for rescan or run-scoped counts\n")
	fmt.Fprintf(os.Stderr, "  -depth <1..4> | -scan-depth <1..4>          Optional scan depth for domain scans\n")
	fmt.Fprintf(os.Stderr, "  -wafbypass | -waf-bypass                    Enable WAF bypass for URL, domain, and file scans\n")
	fmt.Fprintf(os.Stderr, "  -keywords <a,b> | -scan-keywords <a,b>      Optional domain scan keywords\n")
	fmt.Fprintf(os.Stderr, "  -extensions <a,b> | -scan-extensions <a,b>  Optional domain scan extensions\n")
	fmt.Fprintf(os.Stderr, "  -H <input>                                  Custom HTTP headers to send along with request to scan\n")
	fmt.Fprintf(os.Stderr, "  -silent                                     Silent the logo\n")
	fmt.Fprintf(os.Stderr, "  -up, --update                                Check for updates and show update command\n")
	fmt.Fprintf(os.Stderr, "  -duc, --disable-update-check                Disable automatic update check on startup\n\n")

	fmt.Fprintf(os.Stderr, "Scans:\n")
	fmt.Fprintf(os.Stderr, "  -count                                      Show the counts of reconnaissance data and secrets count\n")
	fmt.Fprintf(os.Stderr, "  --urls \"page=<page number> limit=<number>\"   Fetch all scanned URLs (default: page=1, limit=100)\n")
	fmt.Fprintf(os.Stderr, "  --domains \"page=<page number> limit=<number>\" Fetch all scanned domains (default: page=1, limit=100)\n")
	fmt.Fprintf(os.Stderr, "  --files \"page=<page number> limit=<number>\"  Fetch all scanned files (default: page=1, limit=100)\n\n")

	fmt.Fprintf(os.Stderr, "Advanced Scan:\n")
	fmt.Fprintf(os.Stderr, "  Supported scan types:\n")
	fmt.Fprintf(os.Stderr, "    -wafbypass                               URL, domain, and file scans\n")
	fmt.Fprintf(os.Stderr, "    -depth, -keywords, -extensions           Domain scans only\n")
	fmt.Fprintf(os.Stderr, "  Allowed extensions: html, php, txt, js, xml, json, map, xhtml, aspx\n")
	fmt.Fprintf(os.Stderr, "  Examples:\n")
	fmt.Fprintf(os.Stderr, "    jsmon -u \"https://example.com/app.js\" -wafbypass -wksp <wksp id>\n")
	fmt.Fprintf(os.Stderr, "    jsmon -d \"example.com\" -depth 3 -keywords \"api,admin\" -extensions \"js,json\" -wafbypass -wksp <wksp id>\n")
	fmt.Fprintf(os.Stderr, "    jsmon -f urls.txt -wafbypass -wksp <wksp id>\n\n")

	fmt.Fprintf(os.Stderr, "Data:\n")
	fmt.Fprintf(os.Stderr, "  -workspaces                                 Fetch all workspaces\n")
	fmt.Fprintf(os.Stderr, "  -issues \"page=<n> limit=<n> ...\"            Fetch dashboard vulnerabilities for a workspace (default: page=1, limit=100)\n")
	fmt.Fprintf(os.Stderr, "                                              Supported options: severity, dateFrom, dateTo\n")
	fmt.Fprintf(os.Stderr, "                                              Example: -issues \"page=1 limit=20 severity=critical,high dateFrom=2026-04-01 dateTo=2026-04-14\"\n")
	fmt.Fprintf(os.Stderr, "  -secrets \"page=<number> limit=<number> runId=<id> version=<n> secretType=<type>\"\n")
	fmt.Fprintf(os.Stderr, "                                              Fetch all secrets for a workspace (default: page=1, limit=100)\n")
	fmt.Fprintf(os.Stderr, "                                              Supported options: page, limit, runId, version, lastScannedOn, dateFrom, dateTo, search, secretType\n")
	fmt.Fprintf(os.Stderr, "                                              Example: -secrets \"page=1 limit=50 secretType='Stripe Secret Key'\"\n")
	fmt.Fprintf(os.Stderr, "  -recon \"field=<name> page=<number> limit=<number> runId=<id> version=<n>\"\n")
	fmt.Fprintf(os.Stderr, "                                              Fetch the reconnaissance data (default: page=1, limit=100)\n")
	fmt.Fprintf(os.Stderr, "                                              Example: -recon \"field=extractedUrls page=3 limit=50\"\n\n")

	fmt.Fprintf(os.Stderr, "Reverse Search:\n")
	fmt.Fprintf(os.Stderr, "  -rsearch \"<field name>=<value>\"             Search the source of the result where it comes from\n")
	fmt.Fprintf(os.Stderr, "                                              Example: -rsearch \"apipaths=@azure/msal-browser\"\n\n")

	fmt.Fprintf(os.Stderr, "Filter:\n")
	fmt.Fprintf(os.Stderr, "  -filters \"<fieldname>=<keyword> page=<number> limit=<number> runId=<id> version=<n>\"\n")
	fmt.Fprintf(os.Stderr, "                                                    Match keywords in the field data in reconnaissance results\n")
	fmt.Fprintf(os.Stderr, "                                                    (default: page=1, limit=100)\n")
	fmt.Fprintf(os.Stderr, "                                                    Example: -filters \"urls=github.com page=2 limit=50\"\n\n")

	fmt.Fprintf(os.Stderr, "Help:\n")
	fmt.Fprintf(os.Stderr, "  -h, --help                                  Show this help message\n\n")

	fmt.Fprintf(os.Stderr, "Field Names:\n")
	fmt.Fprintf(os.Stderr, "  -recon, -rsearch:\n")
	fmt.Fprintf(os.Stderr, "    apiPaths, urls/jsurls (scanned URLs), extractedUrls, extractedDomains, ip, emails, s3Buckets, s3takeovers, gqlQueries, gqlMutations, gqlMutaions, gqlFragments, param (extracted parameter),\n")
	fmt.Fprintf(os.Stderr, "    npmPackages, npmConfusion, guids, localhost, expiredDomains, allAwsAssets, socialUrls,\n")
	fmt.Fprintf(os.Stderr, "    portUrls, extensionUrls\n\n")
	fmt.Fprintf(os.Stderr, "  -filters:\n")
	fmt.Fprintf(os.Stderr, "    jsurls, apiPaths, urls, emails, gqlQueries, gqlMutations, gqlMutaions, sqlFragments, param (extracted parameter)\n")
}

// parseHeadersAndFilterArgs parses headers from command line arguments and returns
// both the headers map and a filtered args list without -H flags
// Supports multiple -H flags like: -H "Header1: value1" -H "Header2: value2"
func parseHeadersAndFilterArgs() (map[string]string, []string) {
	headers := make(map[string]string)
	args := os.Args[1:]
	filteredArgs := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		if args[i] == "-H" || args[i] == "--header" {
			if i+1 < len(args) {
				headerValue := args[i+1]
				// Parse header in format "Header-Name: value"
				parts := strings.SplitN(headerValue, ":", 2)
				if len(parts) == 2 {
					key := strings.TrimSpace(parts[0])
					value := strings.TrimSpace(parts[1])
					if key != "" {
						headers[key] = value
					}
				}
				i++ // Skip the next argument as it's the header value
			}
			// Don't add -H and its value to filteredArgs
		} else {
			filteredArgs = append(filteredArgs, args[i])
		}
	}

	return headers, filteredArgs
}

func looksLikeKeyValueArg(arg string) bool {
	return arg != "" && !strings.HasPrefix(arg, "-") && strings.Contains(arg, "=")
}

type kvToken struct {
	text   string
	quoted bool
}

// Tokenize key=value options while keeping quoted values with spaces intact.
func tokenizeKeyValueOptions(raw string) []kvToken {
	var tokens []kvToken
	n := len(raw)
	i := 0
	for i < n {
		for i < n && (raw[i] == ' ' || raw[i] == '\t' || raw[i] == '\n' || raw[i] == '\r') {
			i++
		}
		if i >= n {
			break
		}
		var b strings.Builder
		quoted := false
		for i < n && raw[i] != ' ' && raw[i] != '\t' && raw[i] != '\n' && raw[i] != '\r' {
			ch := raw[i]
			if ch == '\'' || ch == '"' {
				if end := strings.IndexByte(raw[i+1:], ch); end >= 0 {
					quoted = true
					b.WriteString(raw[i+1 : i+1+end])
					i += end + 2
					continue
				}
			}
			b.WriteByte(ch)
			i++
		}
		tokens = append(tokens, kvToken{text: b.String(), quoted: quoted})
	}
	return tokens
}

func parseKeyValueOptions(raw string) map[string]string {
	options := make(map[string]string)
	lastKey := ""
	lastQuoted := false
	for _, tok := range tokenizeKeyValueOptions(strings.TrimSpace(raw)) {
		if eqIdx := strings.IndexByte(tok.text, '='); eqIdx > 0 && !strings.ContainsAny(tok.text[:eqIdx], " \t\n\r") {
			key := strings.ToLower(strings.TrimSpace(tok.text[:eqIdx]))
			value := strings.TrimSpace(tok.text[eqIdx+1:])
			if key != "" && value != "" {
				options[key] = value
				lastKey = key
				lastQuoted = tok.quoted
			} else {
				lastKey = ""
				lastQuoted = false
			}
			continue
		}
		if lastKey != "" && !lastQuoted && tok.text != "" {
			options[lastKey] += " " + tok.text
		}
	}
	return options
}

func parseSecretsOptions(raw string) (int, api.SecretsQueryOptions, error) {
	page := 1
	limit := 100
	options := api.SecretsQueryOptions{}
	if raw != "" {
		parsedOptions := parseKeyValueOptions(raw)
		if value := parsedOptions["page"]; value != "" {
			parsedPage, err := parsePositiveInt(value, "page")
			if err != nil {
				return 0, options, fmt.Errorf("Invalid page number format. Use -secrets \"page=<number>\" (e.g., -secrets \"page=2\")")
			}
			page = parsedPage
		}
		if value := parsedOptions["limit"]; value != "" {
			parsedLimit, err := parsePositiveInt(value, "limit")
			if err != nil {
				return 0, options, fmt.Errorf("Invalid limit format. Use -secrets \"limit=<number>\" (e.g., -secrets \"limit=50\")")
			}
			limit = parsedLimit
		}
		options.RunID = parsedOptions["runid"]
		options.Version = parsedOptions["version"]
		options.LastScannedOn = parsedOptions["lastscannedon"]
		options.FormDate = parsedOptions["formdate"]
		if options.FormDate == "" {
			options.FormDate = parsedOptions["fromdate"]
		}
		if options.FormDate == "" {
			options.FormDate = parsedOptions["datefrom"]
		}
		options.ToDate = parsedOptions["todate"]
		if options.ToDate == "" {
			options.ToDate = parsedOptions["dateto"]
		}
		options.Search = parsedOptions["search"]
		options.SecretType = parsedOptions["secrettype"]
	}
	options.Limit = fmt.Sprintf("%d", limit)
	if options.Version != "" && options.RunID == "" {
		return 0, options, fmt.Errorf("version requires runId. Use -secrets \"runId=<id> version=<number>\"")
	}
	return page, options, nil
}

func parseCSVValues(value string) []string {
	parts := strings.Split(value, ",")
	values := make([]string, 0, len(parts))
	seen := make(map[string]bool)
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" && !seen[part] {
			seen[part] = true
			values = append(values, part)
		}
	}
	return values
}

func parseScanExtensions(value string) []string {
	parts := strings.Split(value, ",")
	values := make([]string, 0, len(parts))
	seen := make(map[string]bool)
	for _, part := range parts {
		part = strings.TrimSpace(strings.ToLower(strings.TrimLeft(part, ".")))
		if part != "" && !seen[part] {
			seen[part] = true
			values = append(values, part)
		}
	}
	return values
}

func invalidScanExtensions(extensions []string) []string {
	invalid := make([]string, 0)
	for _, extension := range extensions {
		if !allowedScanExtensions[extension] {
			invalid = append(invalid, extension)
		}
	}
	return invalid
}

func parsePositiveInt(value, fieldName string) (int, error) {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("invalid %s value %q", fieldName, value)
	}
	return parsed, nil
}

func parseIssuesOptions(raw string) (api.IssuesQueryOptions, error) {
	options := api.IssuesQueryOptions{
		Page:  1,
		Limit: 100,
	}

	raw = strings.TrimSpace(raw)
	if raw == "" {
		return options, nil
	}

	for _, part := range strings.Fields(raw) {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			return options, fmt.Errorf("invalid issues option %q. Use key=value pairs", part)
		}

		key := strings.ToLower(strings.TrimSpace(kv[0]))
		value := strings.TrimSpace(kv[1])
		if value == "" {
			return options, fmt.Errorf("missing value for issues option %q", key)
		}

		switch key {
		case "page":
			page, err := parsePositiveInt(value, "page")
			if err != nil {
				return options, err
			}
			options.Page = page
		case "limit":
			limit, err := parsePositiveInt(value, "limit")
			if err != nil {
				return options, err
			}
			options.Limit = limit
		case "severity":
			options.Severity = parseCSVValues(value)
		case "datefrom":
			options.DateFrom = value
		case "dateto":
			options.DateTo = value
		default:
			return options, fmt.Errorf("unsupported issues option %q", key)
		}
	}

	return options, nil
}
