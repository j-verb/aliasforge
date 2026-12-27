# AliasForge-managed Bash integration. Source once in a new shell.
# Keeps the generated alias file as data; never evaluates a saved command.
if ! \builtin declare -p __aliasforge_loaded >/dev/null 2>&1; then
    \builtin declare -gA __aliasforge_loaded
    __aliasforge_loaded=()
    \builtin declare -gA __aliasforge_previous
    __aliasforge_previous=()
fi

function __aliasforge_refresh() {
    \builtin local -A desired
    desired=()
    \builtin local file="$HOME/.config/aliasforge/aliases.bash"
    \builtin local line header name value inner command
    \builtin local prefix='\builtin alias -- ' quote="'" escaped="'\\''"

    # Parse a single open copy of the atomically written managed file.
    # Only modify live aliases after every line has been validated.
    if [[ ${1-} != --clear ]]; then
        [[ -f $file ]] || \builtin return 0
        {
            if ! IFS= \builtin read -r header || [[ $header != '# Managed by AliasForge. Use aliasforge to make changes.' ]]; then
                \builtin printf '%s\n' 'AliasForge: invalid managed file; live aliases unchanged.' >&2
                \builtin return 1
            fi
            while IFS= \builtin read -r line || [[ -n $line ]]; do
                [[ -n $line ]] || \builtin continue
                if [[ $line != "$prefix"* ]]; then
                    \builtin printf '%s\n' 'AliasForge: invalid managed definition; live aliases unchanged.' >&2
                    \builtin return 1
                fi
                value=${line#"$prefix"}
                name=${value%%=*}
                value=${value#*=}
                if [[ ! $name =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]*$ || ${#value} -lt 2 || $value != "$quote"*"$quote" || ${desired[$name]+present} ]]; then
                    \builtin printf '%s\n' 'AliasForge: invalid managed definition; live aliases unchanged.' >&2
                    \builtin return 1
                fi
                inner=${value:1:${#value}-2}
                command=${inner//"$escaped"/"$quote"}
                if [[ $command != *[![:space:]]* || "$quote${command//"$quote"/"$escaped"}$quote" != "$value" || $command =~ [[:cntrl:]] ]]; then
                    \builtin printf '%s\n' 'AliasForge: invalid managed command; live aliases unchanged.' >&2
                    \builtin return 1
                fi
                desired["$name"]=$command
            done
        } < "$file" || \builtin return 1
    fi

    # Remove definitions we previously loaded, but never erase an unrelated
    # alias the user has subsequently changed. Restore any original alias
    # that existed before AliasForge took ownership of the same name.
    for name in "${!__aliasforge_loaded[@]}"; do
        if [[ ! ${desired[$name]+present} ]]; then
            if [[ ${BASH_ALIASES[$name]+present} && ${BASH_ALIASES[$name]} == "${__aliasforge_loaded[$name]}" ]]; then
                \builtin unalias -- "$name"
                if [[ ${__aliasforge_previous[$name]+present} ]]; then
                    \builtin alias -- "$name=${__aliasforge_previous[$name]}"
                fi
            fi
            \builtin unset "__aliasforge_loaded[$name]" "__aliasforge_previous[$name]"
        fi
    done

    for name in "${!desired[@]}"; do
        # Capture a pre-existing alias, including one changed externally
        # since the last refresh, so it can be restored later.
        if [[ ! ${__aliasforge_loaded[$name]+present} || ! ${BASH_ALIASES[$name]+present} || ${BASH_ALIASES[$name]} != "${__aliasforge_loaded[$name]}" ]]; then
            if [[ ${BASH_ALIASES[$name]+present} ]]; then
                __aliasforge_previous["$name"]=${BASH_ALIASES[$name]}
            else
                \builtin unset "__aliasforge_previous[$name]"
            fi
        fi
        \builtin alias -- "$name=${desired[$name]}"
        __aliasforge_loaded["$name"]=${desired[$name]}
    done
    \builtin return 0
}

# Do not replace an unrelated function created by the user.
if ! \builtin declare -F aliasforge >/dev/null; then
    function aliasforge() {
        \builtin local status=0
        ALIASFORGE_BASH_WRAPPER=1 \builtin command aliasforge "$@" || status=$?
        if [[ $status == 0 ]]; then
            case ${1-} in
                disable)
                    \__aliasforge_refresh --clear || status=$?
                    \builtin unset -f aliasforge
                    ;;
                ''|add|edit|rename|delete|restore|import|init)
                    \__aliasforge_refresh || status=$?
                    ;;
            esac
        fi
        \builtin return "$status"
    }
fi

\__aliasforge_refresh
