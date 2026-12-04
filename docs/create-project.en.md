# Create a project from the template

[简体中文](create-project.md) · **English**

The project creation tool copies the server, protocol and table sources from your workspace into three independent Git repositories. The new server continues to use the same sibling framework checkout. Install Git, Go and the [local build tools](getting-started.en.md), run `Install-ProtocolTools` in the template, then run the following from the template root.

```bat
scripts\Create-Project.bat git.example.com/game/mygame
```

```sh
sh scripts/Create-Project.sh git.example.com/game/mygame
```

Replace the example with your Go module path, omitting `https://`. This creates `mygame`, `mygame_protocol` and `mygame_tables`. For paths ending in a major version such as `/v2`, the tool uses the preceding segment for the directory name. None of the three destination directories may already exist.

The tool copies the current contents of tracked files and any untracked files that Git does not ignore. It skips deleted files. For sources downloaded as ZIP files, it follows the ignore rules in the source directories. It updates module and shared-repository references in text files, copies the two prepared protocol tools, regenerates protocols and tables, and checks for leftover references to the old module. It then runs `Build` to generate module imports, compile the binaries and run static checks. The new repositories have no commits or remotes.

If copying fails, inspect the directories it created. Verify their contents can be removed before starting over. If copying finished but generation or compilation failed, fix the tool configuration in the **new server directory** and resume at the failed step with `Generate-Protocol`, `Generate-Tables` or `Build`. Future template changes do not propagate to existing projects automatically.

### Enable the build workflow for a new project

The creation tool initializes local repositories. Before using GitHub Actions, create the new source repositories on your hosting platform and publish their commits. Check the repository URLs, branches and directory names in the copied [Build gateway workflow](../.github/workflows/build-gateway.yml). Check that each commit in the [pinned revisions](../ops/ci/source-revisions.json) belongs to its corresponding repository. New protocol and table repositories have their own histories and cannot use the upstream template's commit IDs. For private repositories, give the build machine read-only access.
