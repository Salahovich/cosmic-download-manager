# AI agents

How agents in apps such as Claude Code, Codex and Cursor download files with Cosmic. The [overview](architecture.md)
shows the parts.

![From a request to an agent to a file in Cosmic](diagrams/engine-agent.svg)

Cosmic is a server of the [Model Context Protocol](https://modelcontextprotocol.io) (MCP). Settings, AI agents adds it to an
app with one click. For any other app, it shows the command: `cosmic-download-manager.exe --mcp`.

**How they talk.** The app starts Cosmic a second time and talks to it over its input and output. That second Cosmic opens no
window and knows nothing but the protocol ([server.go](../internal/agent/server.go)). It passes each request through a Unix
socket to the Cosmic that is running, the same way as the [browser extension](browser-extension.md) does, and both share that
code ([door](../internal/door)). If no Cosmic runs, the first request starts one in the tray. There is no open port, so no web
page can reach it. It ends together with the app, and an update of Cosmic does not have to wait for that.

**What an agent can do.**

| Tool | Does |
| --- | --- |
| `inspect_link` | Says what is behind a link: a file, a video with its qualities, a playlist, a torrent, or what is inside an archive |
| `find_files` | Lists the files on a page, or on a whole website |
| `download` | Asks for up to 100 files, with a name, quality, folder, group, checksum or time |
| `list_downloads` | Lists downloads with their progress, and the path of finished files |
| `wait_for_downloads` | Returns when they are finished, declined or failed. Tells the app the progress until then |
| `change_downloads` | Pauses, resumes, starts or snoozes |
| `cancel_downloads` | Cancels what is not finished, or takes a question back |
| `show_cosmic` | Opens the window |

**The person decides.** Cosmic looks at a link first, so nobody is asked about one that does not work. Then one link opens the
[small window](browser-extension.md), and several open the New download window. Both are the usual forms, filled in with
what the agent wants, and they say who asks. The agent gets an answer at once, with a ticket (`ask-…`), and can wait
for the decision or do something else ([agents.go](../internal/app/agents.go)). Tickets live as long as Cosmic runs.

Settings, AI agents has three choices for that: ask, start, or refuse. An agent may read a page that tells it to
download something, so even with "start" Cosmic asks about a folder other than the usual one, about the first torrent,
and about tools for videos that are not installed yet.

**What an agent cannot do.** It cannot open a file, delete a finished one, change settings, or see cookies and sign-ins. It only
sees downloads that some agent has asked for, unless the person allows all. It never gets the path of a file that the
[security check](engine.md#security-check) calls dangerous. A folder has to be on this computer, because a path on a
network would send the name and a proof of the password of the person to another computer.

**The person sees everything.** Each download in the list carries the name of its agent, the filter finds them, and the
settings page lists the last 50 things that agents did since Cosmic was opened. The name comes from the app, so it is
a label and no proof.

**Setting up an app** ([apps.go](../internal/agent/apps.go)).

| App | How |
| --- | --- |
| Claude Code, Codex | With their own command, because they write their settings while they run |
| Claude Desktop, Cursor, VS Code with Copilot, Gemini CLI | In their settings file. Comments, order and everything else stay, and a file that Cosmic cannot read is left alone |

Uninstalling Cosmic takes it out of all of them.

Claude Desktop can come as a Windows package. Windows then gives the programs that it starts another folder for their data. So
Cosmic writes the settings where that Claude reads them, and has the shell of Windows start it instead of the agent's side
([start_windows.go](../internal/door/start_windows.go)). Otherwise the person would see an empty list.
