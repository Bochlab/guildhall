# AI agents and CI

An Owner of an Organization can connect an agent too, to ask who is in which team and Work Role, or to change it: see [below](#an-agent-for-your-organization).

Your own AI agent can write Range designs, Courses and Scenarios with you in the Forge. It speaks MCP with Guildhall at `<GUILDHALL_URL>/mcp`, with an API key of yours.

A key can read and change drafts, make a release, start its Test run and make a Scenario from what is published. It can never submit for review, approve or publish, nor schedule, run or end a Simulation, and it ends on its date. What a key saved is marked on the project's page.

## Connect an agent

Ask your client to wait for your confirmation before `start_test_run` or `destroy_test_range`. Starting a Test run uses real Ludus capacity. Guildhall checks permissions and ownership but does not pause for a second approval. Keep human review and publication in the Forge. See [protocol examples](api.md#call-a-tool) and [tool permissions](api.md#tools).

On the Forge's Home, press **Set it up** at "Let an AI agent help". It makes a key and shows the two things any agent needs to add Guildhall as a remote MCP server: the address and the key, which it shows once. **Show me the commands** gives the lines for a terminal. Use those there, as a key typed into a command stays in the shell's history.

By hand, in bash or zsh, first keep the key in your home. This asks for it, so that it lands in no shell history:

```bash
printf 'Paste the key: '; read -rs KEY && (umask 077; mkdir -p ~/.config/guildhall; rm -f ~/.config/guildhall/key; printf %s "$KEY" > ~/.config/guildhall/key); unset KEY
```

Then run the line of your agent once, by itself: an agent's command may swallow a line pasted after it.

### Claude Code

```bash
claude mcp add --scope user --transport http guildhall '<GUILDHALL_URL>/mcp' --header 'Authorization: Bearer ${GUILDHALL_API_KEY}'
```

Start it with `GUILDHALL_API_KEY=$(cat ~/.config/guildhall/key) claude`.

### Codex

```bash
codex mcp add guildhall --url '<GUILDHALL_URL>/mcp' --bearer-token-env-var GUILDHALL_API_KEY
```

Start it with `GUILDHALL_API_KEY=$(cat ~/.config/guildhall/key) codex`.

### opencode

```bash
opencode mcp add guildhall --global --url '<GUILDHALL_URL>/mcp' --header 'Authorization=Bearer {file:~/.config/guildhall/key}'
```

Start it with `opencode`.

### Antigravity

```bash
printf 'Paste the key: '; read -rs KEY && agy mcp add --type http -H "Authorization: Bearer $KEY" guildhall '<GUILDHALL_URL>/mcp'; unset KEY
```

Start it with `agy`. It needs no key file, as it asks for the key and keeps it itself, in `~/.gemini/config/mcp_config.json`. The key is an argument of `agy` for a moment, which others on the same computer could read. For an https address its app takes the key without that, as an extra header of a custom MCP server.

### When it is connected

- To see that it works, type `/mcp` in the agent (`/mcps` in opencode). Then ask it to read Guildhall's instructions and guide, and make something with you.
- To add an illustration, ask the agent to open the art guide with `read_guide` and save the image with the page in one draft revision. The limit includes the encoded image and the rest of the request. Add larger pictures, recordings and packages in the Forge. See the [MCP tool reference](api.md#tools) for formats and the size limit.
- Confirm the project, release and Unit with the agent before a Test run, which deploys a real Range. Do the solution on that Range yourself, or give the agent a way in.

- For a group exercise, ask it something like "Make a Scenario from the Small network design for people new to the team, and show me the briefing first." Read the briefing before it is made, as it does not change after: participants see it before they start, so it holds no answers. Then schedule it in **Teach > Simulations**.

Any other agent that speaks MCP over HTTP needs the address and the header `Authorization: Bearer <key>`. If one does not connect, see [Troubleshooting](troubleshooting.md#an-agent-does-not-reach-guildhall).

## An agent for your Organization

On your Profile, make a key for **Reading my Organizations** or **Reading and changing my Organizations**, then connect your agent with the lines above. Ask it things such as "Who in Night Shift has no Work Role yet?" "Make a table of everybody who is a Host Analyst, by team" or "Who has waited longest for a signature?".

- It reads the record of the Organizations you are an Owner of. Of one you are only in, it sees what everybody in it does.
- If you run none, your key is for **Looking at my Organization**: who is where, who has which qualification, its Skillbook, and how ready the teams are.
- With a key that may change them, it shows you what a change would do to each person before it does it. Ask your client to wait for your confirmation before `change_people`.
- It can draft a Skillbook: give it your list of what a Host Analyst has to show, and ask for line items a trainer can judge by. What it suggests waits in **Org** as the next version. You read it there and send it to be approved.
- It can add somebody who has an account, if you ask it to.
- You name Owners and trainers, answer requests, invite people by link, sign, approve a Skillbook and certify yourself. No key does.

A dashboard or a script uses the same key with the [Organizations API](api.md#organizations-api).

An Admin's key for **Guildhall's settings** lets an agent read the settings, and turn on or off that participants of a Simulation see who watches their screen. It changes nothing else.

## Skills for an agent that works in a folder

Over MCP the `read_guide` tool has guides for Courses, Range designs and illustrations. An agent that writes files in a folder of its own, such as your content's Git repository, can have the same text as skills. On the Forge's Home, press **Set it up**, make a key, and choose **Download the guides as skills**. Or run this there:

```bash
printf 'Authorization: Bearer %s\n' "$(cat ~/.config/guildhall/key)" |
  curl -fsS -H @- '<GUILDHALL_URL>/api/forge/skills' -o guildhall-skills.zip
unzip guildhall-skills.zip -d .agents/skills    # .claude/skills for Claude Code
```

Get them again after an update of Guildhall. There is one for Courses, one for Range designs and one for banners.

## Check a folder from CI

Make a key on your Profile. `guildhall check` sends a folder of content to the server, which saves it as drafts and answers with what its Check found:

```bash
export GUILDHALL_URL=https://guildhall.example.com
export GUILDHALL_API_KEY_FILE=~/.config/guildhall/key   # or GUILDHALL_API_KEY; never an argument
guildhall check --json my-content
```

| Exit code | Meaning |
|---|---|
| 0 | nothing is wrong; it may print what is good to know |
| 1 | problems, listed |
| 2 | wrong use |
| 3 | not checked, or someone saved a newer revision: read what changed, then use `--latest` to save on top, as CI always does |
| 4 | nothing is wrong so far, but a Range design named there is to be published first |

The key is sent over https only, or to the same machine. `--insecure-http` allows plain http on a home network, where others could read it.
