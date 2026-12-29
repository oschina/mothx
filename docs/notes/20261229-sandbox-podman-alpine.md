# MothX 沙箱内运行 rootless podman 的限制

在 MothX 的 bash 沙箱（bwrap 全量限制）里直接执行 rootless podman 会失败。记录本地环境事实、失败点和已验证的绕过方式。镜像仓库网络问题不在本记录范围内。

## 沙箱环境事实

- `/` 为只读挂载（`ro,nosuid,nodev,...`），`/run`、`/tmp` 初始为只读 tmpfs。
- 只有项目目录、`~/.mothx`、任务 cache/scratch 是单独绑定的 `rw` 路径；`~/.local/share/containers` 不可写。
- `XDG_RUNTIME_DIR` 为空。
- 进程状态为 `NoNewPrivs: 1`、`CapEff: 0`。
- 内核允许非特权 user namespace（`unshare -U true` 成功），单 UID 映射 `unshare -Ur id` 可用。
- `/etc/subuid`、`/etc/subgid` 均为 `free:100000:65536`。

## 直接失败点

1. 运行时目录只读

```text
Failed to obtain podman configuration: mkdir /run/user/1000/libpod: read-only file system
```

rootless podman 默认使用 `/run/user/1000/...` 作为 runroot、events 和临时目录。

2. `newuidmap` 无法写映射

```text
running `/usr/bin/newuidmap 18 0 1000 1 1 100000 65536`:
newuidmap: write to uid_map failed: Operation not permitted
```

podman 依据 `/etc/subuid` 建立多段映射。`newuidmap` 虽有 setuid 位，但沙箱的 `NoNewPrivs=1` 与根文件系统 `nosuid` 让它无法取得写 `uid_map` 的权限。单 UID 映射（`0 -> 1000`）不需要它。

3. 已有存储不能直接使用

`~/.local/share/containers/storage` 约 5.8G、61 个镜像，其中包含 `localhost/alpine:latest`，但：

- 存储路径在沙箱内只读；
- 存储数据库记录的 `runroot=/run/user/1000/containers`、`tmp_dir=/run/user/1000/libpod/tmp` 都位于只读的 `/run`；
- 改用其他 `--runroot` 会报：

```text
database run root "/run/user/1000/containers" does not match our run root "..."
```

复用临时初始化过的空存储时，驱动不一致也会报：

```text
database graph driver "overlay" does not match our graph driver "vfs"
```

## 已验证的绕过方式

嵌套一层 `bwrap`，只放开当前任务目录，其余保持只读：

- `--ro-bind / /`，`--tmpfs /run`
- `--bind <任务目录> <任务目录>`
- `--dev-bind /dev/null /etc/subuid`、`--dev-bind /dev/null /etc/subgid`
- `--proc /proc`、`--dev /dev`
- 环境变量 `TMPDIR`、`XDG_RUNTIME_DIR` 指向任务目录

podman 会提示找不到 subuid 范围，并改用：

```text
Using rootless single mapping into the namespace. ...
```

此时 `uid_map` 为 `0 1000 1`，不再调用 `newuidmap`。

容器存储放在任务目录内：

1. 从已有存储的基础层只读取 Alpine 3.19.0 rootfs（层内 `/etc/alpine-release` 为 3.19.0，包含 `bin/`、`sbin/apk` 等）。
2. 用 `tar --owner=0 --group=0` 打包。使用 `--numeric-owner` 保留宿主机 `1000:1000` 时，解包报 `lchown /bin: invalid argument`，因为单映射命名空间里没有 uid 1000。
3. `podman import` 导入为 `localhost/alpine:local`。
4. `podman run --rm --network=host ... /bin/sh -c ...` 成功输出 `3.19.0`、`uid=0(root)`、宿主机内核版本及测试文本。

清理时注意导入的层目录保留了镜像里的 `0555`/`0444` 权限，直接删除会 `Permission denied`，需要先 `chmod -R u+rwX`。

## 已知限制

- 单映射下只有 uid 0 被映射。运行时会出现大量 `Additional gid=N is not present in the user namespace, skip setting it` 警告，`id` 会显示多个 `65534(nobody)` 附加组；依赖多 uid 属主的镜像可能失败。
- 根挂载不是 shared mount，podman 会警告 `"/" is not a shared mount, this could cause issues or missing mounts with rootless containers`。简单命令可运行，复杂 bind mount 未验证。
- 不应通过放宽沙箱的 `no_new_privs`/`nosuid` 来让默认 rootless podman 工作；当前限制与默认 subuid 多映射不兼容，沙箱内需要 podman 时使用上述单映射和任务目录存储方式。
