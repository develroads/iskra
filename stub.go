package iskra

// The shells' stubs: each a short function that hands the words before the cursor to the binary as
// arguments (`prog __complete <words>`, cobra's protocol) and gives its answer to the shell. None evaluates the
// line, the answer or anything else (no eval, no Invoke-Expression); the binary filters, so a stub
// stays linear. The documented install runs `prog completion <shell>` at the shell's start, so an upgraded binary's
// stub is the one used.

// Shells are the shells `completion <shell>` writes a stub for.
var Shells = []string{"bash", "zsh", "fish", "powershell", "nushell"}

// shellCompletion is CompletionCmd's argument.
var shellCompletion string

// CompletionCmd is `<prog> completion <shell>`: a table puts it among its root's Subs.
var CompletionCmd = Cmd{
	Name: "completion", Effect: Read, Run: runCompletion,
	Help: "the shell's completion script (bash, zsh, fish, powershell, nushell)",
	Long: "Its first lines say how to load it. Load it at the shell's start, so it always matches the binary:\n" +
		"bash and zsh from a process substitution, fish from a pipe, PowerShell and nushell from a file.\n",
	Args:  []Arg{{Name: "shell", Str: &shellCompletion, Enum: Shells, Help: "the shell"}},
	Exits: []Exit{{Code: 0, Means: "the script written"}, {Code: 2, Means: "usage"}},
}

func runCompletion(c *Ctx) int {
	b := AppendStub(scratch[:0], shellCompletion, c.Path[0].Name)
	if len(b) == 0 {
		return 2
	}
	c.Out.Write(b)
	return 0
}

// AppendStub appends shell's completion script for the program prog (its root's name: [a-z0-9-]); nothing for a
// shell it does not know.
func AppendStub(b []byte, shell, prog string) []byte {
	t := ""
	switch shell {
	case "bash":
		t = bashStub
	case "zsh":
		t = zshStub
	case "fish":
		t = fishStub
	case "powershell":
		t = pwshStub
	case "nushell":
		t = nuStub
	default:
		return b
	}
	for i := 0; i < len(t); i++ {
		if t[i] == '@' && i+1 < len(t) { // @P the program, @F the program as a name in a shell's own words
			switch t[i+1] {
			case 'P':
				b = append(b, prog...)
				i++
				continue
			case 'F':
				for j := 0; j < len(prog); j++ {
					if ch := prog[j]; ch == '-' {
						b = append(b, '_')
					} else {
						b = append(b, ch)
					}
				}
				i++
				continue
			}
		}
		b = append(b, t[i])
	}
	return b
}

// bash: COMP_WORDS split `--name=value` at the `=` and `a:b` at the `:` (COMP_WORDBREAKS); the words are joined again
// for the binary and each candidate cut back to the part bash's word holds; the word being typed is cut at the cursor. No bash-completion package needed; bash 3.2 (macOS's own)
// lacks compopt and mapfile, so neither is needed.
const bashStub = `# @P completion for bash (iskra; cobra's __complete protocol): source <(@P completion bash)
# (bash 3.2, macOS's own, does not source a process substitution: @P completion bash > f, then source f)
_@F_complete() {
	local cur=${COMP_WORDS[COMP_CWORD]} words=() out=() w dir pre c line=${COMP_LINE:0:COMP_POINT}; local i=${#cur}
	while ((i > 0)) && [[ $line != *"${cur:0:i}" ]]; do ((i--)); done; cur=${cur:0:i}
	for ((i = 1; i <= COMP_CWORD; i++)); do
		((i == COMP_CWORD)) && w=$cur || w=${COMP_WORDS[i]}
		if ((i > 1)) && [[ $w == [=:] || ${COMP_WORDS[i-1]} == [=:] ]]; then
			words[${#words[@]}-1]+=$w
		else
			words+=("$w")
		fi
	done
	while IFS= read -r c; do out+=("$c"); done < <(command @P __complete "${words[@]}" 2>/dev/null)
	COMPREPLY=()
	((${#out[@]})) || return 0
	dir=${out[${#out[@]}-1]}
	[[ $dir =~ ^:[0-9]+$ ]] || return 0
	dir=${dir#:}
	unset 'out[${#out[@]}-1]'
	((dir & 1)) && return 0
	pre=${words[${#words[@]}-1]}
	pre=${pre%"$cur"}
	for c in "${out[@]}"; do
		c=${c%%$'\t'*}
		[[ $c == "$pre"* ]] && COMPREPLY+=("${c#"$pre"}")
	done
	if ((dir & 2)) && type compopt >/dev/null 2>&1; then
		compopt -o nospace
	fi
	if ((${#COMPREPLY[@]} == 0 && (dir & 4) == 0)); then
		if type compopt >/dev/null 2>&1; then
			compopt -o default
		else
			while IFS= read -r c; do COMPREPLY+=("$c"); done < <(compgen -f -- "$cur")
		fi
	fi
	return 0
}
complete -F _@F_complete @P
`

// zsh: the words unquoted by (Q), never evaluated; descriptions by _describe, in the binary's order.
const zshStub = `#compdef @P
# @P completion for zsh (iskra; cobra's __complete protocol): source <(@P completion zsh), after compinit
_@F() {
	local -a out cands
	local dir line v d
	out=("${(@f)$(command @P __complete "${(@Q)words[2,CURRENT-1]}" "${(Q)PREFIX}" 2>/dev/null)}")
	dir=${out[-1]}
	[[ $dir == :<-> ]] || return 1
	dir=${dir#:}
	out=("${(@)out[1,-2]}")
	(( dir & 1 )) && return 1
	for line in "${out[@]}"; do
		[[ -n $line ]] || continue
		v=${line%%$'\t'*}
		d=
		[[ $line == *$'\t'* ]] && d=${line#*$'\t'}
		cands+=("${v//:/\\:}${d:+:$d}")
	done
	if (( ${#cands} )); then
		if (( dir & 2 )); then
			_describe -V -t values value cands -S ''
		else
			_describe -V -t values value cands
		fi
	elif (( (dir & 4) == 0 )); then
		_files
	fi
}
if [[ $funcstack[1] == _@F ]]; then
	_@F "$@"
else
	compdef _@F @P
fi
`

// fish: the words before the cursor as fish's tokens, the token being typed as typed; fish filters the candidates by
// it too.
const fishStub = `# @P completion for fish (iskra; cobra's __complete protocol): @P completion fish | source
function __@F_complete
	set -l words (commandline -xpc 2>/dev/null; or commandline -opc)
	set -l out (command @P __complete $words[2..] (commandline -ct) 2>/dev/null)
	set -q out[1]; or return
	set -l dir (string replace -r '^:' '' -- $out[-1])
	string match -qr '^[0-9]+$' -- $dir; or return
	set -e out[-1]
	test (math "bitand($dir, 1)") -eq 0; or return
	printf '%s\n' $out
	if not set -q out[1]; and test (math "bitand($dir, 4)") -eq 0
		__fish_complete_path (commandline -ct)
	end
end
complete -c @P -f -k -a '(__@F_complete)'
`

// PowerShell: the command's elements before the cursor, a quoted one by its value, passed as arguments (`& prog
// __complete @words`), never through Invoke-Expression.
const pwshStub = `# @P completion for PowerShell 7 (iskra; cobra's __complete protocol): @P completion powershell > @P.ps1, then
# . @P.ps1 in $PROFILE
Register-ArgumentCompleter -Native -CommandName '@P' -ScriptBlock {
	param($wordToComplete, $commandAst, $cursorPosition)
	$words = [System.Collections.Generic.List[string]]::new()
	foreach ($e in ($commandAst.CommandElements | Select-Object -Skip 1)) {
		if ($e.Extent.StartOffset -ge $cursorPosition) { break }
		if ($e -is [System.Management.Automation.Language.StringConstantExpressionAst] -and $e.Extent.EndOffset -le $cursorPosition) {
			$words.Add($e.Value)
		} else {
			$words.Add($e.Extent.Text.Substring(0, [Math]::Min($e.Extent.Text.Length, $cursorPosition - $e.Extent.StartOffset)))
		}
	}
	if ($wordToComplete -eq '') { $words.Add('') }
	$out = @(& '@P' __complete @words 2>$null)
	if ($out.Count -eq 0 -or $out[-1] -notmatch '^:(\d+)$') { return }
	$dir = [int]$Matches[1]
	if ($dir -band 1) { return }
	$n = 0
	foreach ($line in ($out | Select-Object -SkipLast 1)) {
		if ($line -eq '') { continue }
		$v, $d = $line -split "` + "`" + `t", 2
		if (-not $d) { $d = $v }
		$n++
		$t = if ($v -match '[\s''"$;,(){}@|&<>#]') { "'" + ($v -replace "'", "''") + "'" } else { $v }
		[System.Management.Automation.CompletionResult]::new($t, $v, 'ParameterValue', $d)
	}
	if ($n -eq 0 -and ($dir -band 4)) {
		# no candidate and no files: the word as it is (PowerShell's file names otherwise; an empty text throws)
		$w = if ($wordToComplete) { $wordToComplete } else { ' ' }
		[System.Management.Automation.CompletionResult]::new($w, $w, 'ParameterValue', $w)
	}
}
`

// nushell: one external completer for every command; this one answers for the program and hands any other to the
// completer that was there (chained, never overwritten). null leaves nushell its files.
const nuStub = `# @P completion for nushell (iskra; cobra's __complete protocol): @P completion nushell | save -f @P.nu, then
# source @P.nu in config.nu
let __@F_iskra = {|spans: list<string>|
    let r = (do { ^($spans | first) __complete ...($spans | skip 1) } | complete)
    let out = ($r.stdout | lines)
    if ($out | is-empty) or not (($out | last) =~ '^:[0-9]+$') { return null }
    let dir = ($out | last | str substring 1.. | into int)
    if ($dir bit-and 1) != 0 { return null }
    let cands = ($out | drop 1 | where {|l| $l != '' } | each {|l|
        let p = ($l | split row -n 2 (char tab))
        if ($p | length) > 1 { {value: $p.0, description: $p.1} } else { {value: $p.0} }
    })
    if ($cands | is-empty) and ($dir bit-and 4) == 0 { return null }
    $cands
}
let __@F_iskra_next = ($env.config.completions.external.completer? | default null)
$env.config.completions.external.completer = {|spans: list<string>|
    if ($spans | first | path basename) == '@P' {
        do $__@F_iskra $spans
    } else if $__@F_iskra_next != null {
        do $__@F_iskra_next $spans
    } else {
        null
    }
}
`
