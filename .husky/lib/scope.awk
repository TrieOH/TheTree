# scope.awk: names a change by the most important thing in it.
#
# Reads changed files, one per line. Each belongs to a tier, and only the
# highest tier present names the change, so an infra or docs file next to a
# product never widens its scope:
#
#   6  a product: its API, website, command, SDKs and generated client   identityx, identityx-ui
#   5  shared code: lib/, tools/go, the other sites             lib-go, trieoh-ui
#   4  infra: dot-folders, compose files, justfile, tools/, e2e infra, e2e
#   3  the portal                                               portal-ui
#   2  docs                                                     docs
#   1  workspace files: lockfiles, go.work, root package.json   root
#
# A product changed only in its website is <product>-ui. Several products are
# apis, fronts, sdks or lib-ts when that is the only side changed, else root.
#
# -v products="identityx payssage"  the products (the folders in api/)
# -v mode=scope                     prints the scope
# -v mode=products                  prints the products changed, one per line
# -v mode=split                     prints each commit a split would make, in
#                                   order: "name<TAB>folder folder ..." then
#                                   its files, each after a tab

function put(t, n, s, d) { tier = t; name = n; side = s; dir = d }

function classify(f,    p, k, n) {
    k = split(f, p, "/")
    if (p[1] == "api") {
        if (k > 2) put(6, p[2], "api", "api/" p[2])
        else put(5, "apis", "", f)
    } else if (p[1] == "front" && k > 2) {
        n = p[2]; sub(/-solid$/, "", n)
        if (n in is_product) put(6, n, "ui", "front/" p[2])
        else put(n == "portal" ? 3 : 5, n "-ui", "", "front/" p[2])
    } else if (p[1] == "sdk" && k > 3) {
        n = tolower(p[3]); sub(/-.*/, "", n)
        if (n in is_product) put(6, n, "sdk", "sdk/" p[2] "/" p[3])
        else put(5, "sdks", "", "sdk/" p[2] "/" p[3])
    } else if (p[1] == "cli" && k > 3) {
        if (p[3] in is_product) put(6, p[3], "cli", "cli/" p[2] "/" p[3])
        else put(5, "cli", "", "cli/" p[2] "/" p[3])
    } else if (p[1] == "lib" && p[2] == "go") {
        put(5, "lib-go", "", "lib/go")
    } else if (p[1] == "lib" && p[2] == "ts" && k > 3) {
        if (p[3] in is_product) put(6, p[3], "lib", "lib/ts/" p[3])
        else put(5, "lib-ts", "", "lib/ts/" p[3])
    } else if (p[1] == "tools" && p[2] == "go") {
        put(5, "tools-go", "", "tools/go")
    } else if (p[1] == "e2e") {
        put(4, "e2e", "", "e2e")
    } else if (k > 1 && (p[1] ~ /^\./ || p[1] == "tools")) {
        put(4, "infra", "", p[1])
    } else if (f ~ /^(compose[^\/]*\.yml|justfile|tools\.versions)$/) {
        put(4, "infra", "", f)
    } else if (k > 1 && (p[1] == "docs" || p[1] == "assets")) {
        put(2, "docs", "", p[1])
        # a product's own docs go along with it in a split
        n = p[3]; sub(/\.md$/, "", n)
        if ((p[2] == "services" || p[2] == "patch-notes") && n in is_product) {
            owner = n; dir = p[1] "/" p[2] "/" p[3]
        }
    } else if (k == 1 && f ~ /\.md$/) {
        put(2, "docs", "", f)
    } else {
        put(1, "root", "", f)
    }
}

# the one key of a set, or "" when it has several
function only(set,    key, n, one) {
    for (key in set) { n++; one = key }
    return n == 1 ? one : ""
}

function scope(    one, s, key, libs, uis, all) {
    if (top == 0) return "root"
    one = only(names)
    if (top == 6) {
        s = only(sides)
        if (one != "") return s == "ui" ? one "-ui" : one
        return s == "api" ? "apis" : s == "ui" ? "fronts" : s == "sdk" ? "sdks" : s == "lib" ? "lib-ts" : "root"
    }
    if (one != "") return one
    if (top == 4) return "infra"
    for (key in names) {
        all++
        if (key ~ /^lib-/) libs++
        if (key ~ /-ui$/) uis++
    }
    return libs == all ? "libs" : uis == all ? "fronts" : "root"
}

function group(title, id,    i, dirs, files, had) {
    for (i = 1; i <= count; i++) {
        if (group_of[i] != id) continue
        if (!((id, dir_of[i]) in had)) { had[id, dir_of[i]] = 1; dirs = dirs (dirs == "" ? "" : " ") dir_of[i] }
        files = files "\t" file[i] "\n"
    }
    if (files != "") printf "%s\t%s\n%s", title, dirs, files
}

BEGIN {
    n = split(products, list, " ")
    for (i = 1; i <= n; i++) is_product[list[i]] = 1
}

$0 != "" {
    owner = ""
    classify($0)
    count++
    file[count] = $0; dir_of[count] = dir; tier_of[count] = tier; name_of[count] = name; owner_of[count] = owner
    if (tier > top) { top = tier; split("", names); split("", sides) }
    if (tier == top) { names[name] = 1; sides[side] = 1 }
    if (tier == 6 && !(name in seen)) { seen[name] = 1; order[++changed] = name }
}

END {
    if (mode == "scope") print scope()
    if (mode == "products") for (i = 1; i <= changed; i++) print order[i]
    if (mode == "split") {
        for (i = 1; i <= count; i++)
            group_of[i] = tier_of[i] == 6 ? name_of[i] : tier_of[i] == 5 ? "/shared" : owner_of[i] in seen ? owner_of[i] : "/rest"
        # shared code first: the products may need it
        group("shared code", "/shared")
        for (i = 1; i <= changed; i++) group(order[i], order[i])
        group("everything else", "/rest")
    }
}
