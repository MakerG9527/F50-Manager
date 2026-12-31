<script setup lang="ts">
import { ref, computed, onMounted } from "vue";
import {
  LayoutDashboard,
  FolderOpen,
  ArrowLeftRight,
  MessageSquare,
  ExternalLink,
  Sun,
  Moon,
  LogOut,
  RefreshCw,
  HardDrive,
  ChevronRight,
  Folder,
  FileText,
  Download,
  Trash2,
  Upload,
  FolderPlus,
  Activity,
  Cpu,
  Clock,
  Router,
  ArrowRight,
  Smartphone,
  Usb,
} from "lucide-vue-next";
import Modem from "./Modem.vue";
type Volume = { Root: string; Label: string; Total: number; Free: number };
type Entry = { Name: string; Version: string; Size: number; Dir: boolean };
type Status = {
  nativeHost?: string;
  smsEntry?: boolean;
  online: boolean;
  mock: boolean;
  deletion: boolean;
  readonly: boolean;
  limit: number;
  device: { Volumes: Volume[] | null; Port: string; Speed: string };
  metrics: {
    platform: string;
    uptime: number;
    heap: number;
    cores: number;
    load?: string;
    VmRSS?: number;
    MemAvailable?: number;
    MemTotal?: number;
  };
};
const nav = ["设备概览", "文件管理", "传输任务"];
const signingIn = ref(location.hash === "#files");
const dark = ref(localStorage.theme === "dark"),
  password = ref(""),
  state = ref<Status>(),
  page = ref(0),
  error = ref(""),
  busy = ref(false);
const path = ref(""),
  items = ref<Entry[]>([]),
  write = ref(false),
  search = ref(""),
  input = ref<HTMLInputElement>();
const drives = computed(() => state.value?.device.Volumes || []);
const m = computed(() => state.value?.metrics);
const visible = computed(() =>
  items.value
    .filter((x) => x.Name.toLowerCase().includes(search.value.toLowerCase()))
    .sort(
      (a, b) =>
        Number(b.Dir) - Number(a.Dir) || a.Name.localeCompare(b.Name, "zh"),
    ),
);
const task = ref<{
  name: string;
  action: string;
  progress: number;
  speed: number;
  status: string;
}>();
let request: XMLHttpRequest | undefined;
function theme() {
  dark.value = !dark.value;
  localStorage.theme = dark.value ? "dark" : "light";
}
function size(n: number) {
  if (n < 0) return "未知";
  const i = Math.min(3, Math.floor(Math.log2(Math.max(1, n)) / 10));
  return (
    (n / 1024 ** i).toFixed(i === 3 ? 2 : i ? 1 : 0) +
    " " +
    ["B", "KiB", "MiB", "GiB"][i]
  );
}
function time(s: number) {
  return Math.floor(s / 3600) + " 小时 " + (Math.floor(s / 60) % 60) + " 分钟";
}
function clear() {
  state.value = undefined;
  items.value = [];
  path.value = "";
  task.value = undefined;
  page.value = 0;
}
async function api(op: string, body = "") {
  const r = await fetch("/api/" + op, {
    method: "POST",
    headers: { "X-F50": "1" },
    body,
  });
  if (r.status === 401) clear();
  if (!r.ok) throw Error(await r.text());
  if (r.status !== 204) return r.json();
}
async function run(fn: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await fn();
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}
async function refresh() {
  state.value = await api("status");
  if (
    !state.value?.online ||
    !drives.value.some((v) => path.value.split("/")[1] === v.Root.slice(1))
  ) {
    path.value = "";
    items.value = [];
  }
  if (page.value === 1 && path.value) await list(path.value);
}
async function login() {
  const pw = password.value;
  password.value = "";
  await api("login", pw);
  await refresh();
}
onMounted(async () => {
  const entry = location.hash;
  if (entry === "#files" || entry === "#gl-expired")
    history.replaceState(null, "", location.pathname);
  await run(refresh);
  signingIn.value = false;
  if (state.value && entry === "#files") page.value = 1;
  if (error.value.trim() === "请重新登录") error.value = "";
  if (!state.value && entry === "#gl-expired")
    error.value = "后台登录已失效，请重新登录路由器或使用独立密码。";
  setInterval(() => {
    if (state.value && !busy.value && !document.hidden)
      run(async () => {
        const old = error.value;
        await refresh();
        error.value = old;
      });
  }, 30000);
});
async function list(p: string) {
  const data = await api("list?" + new URLSearchParams({ path: p }));
  items.value = data.items;
  write.value = data.writable;
  if (path.value !== p) search.value = "";
  path.value = p;
  page.value = 1;
}
function open(p: string) {
  run(() => list(p));
}
function mkdir(root = false) {
  const name = root ? "F50-Manager" : prompt("新建文件夹名称");
  if (name)
    run(async () => {
      await api("mkdir?" + new URLSearchParams({ path: path.value, name }));
      await list(path.value + "/" + name);
    });
}
function remove(f: Entry) {
  if (!confirm("永久删除 " + f.Name + "？此操作无法撤销。")) return;
  const name = prompt("请再次输入完整文件名确认删除");
  if (name !== f.Name) return;
  run(async () => {
    await api(
      "delete?" +
        new URLSearchParams({
          path: path.value,
          name,
          version: f.Version,
          confirm: name,
        }),
    );
    await refresh();
  });
}
function pick() {
  const file = input.value?.files?.[0];
  if (!file) return;
  input.value!.value = "";
  if (
    !file.size ||
    file.size > state.value!.limit ||
    !file.name.includes(".")
  ) {
    error.value = "仅支持有扩展名的非空文件，最大 16 MiB";
    return;
  }
  transfer(file.name, file);
}
function transfer(name: string, file?: File, version = "") {
  run(async () => {
    const xhr = new XMLHttpRequest();
    request = xhr;
    const t = (task.value = {
      name,
      action: file ? "上传" : "下载",
      progress: 0,
      speed: 0,
      status: "等待设备",
    });
    const start = performance.now();
    xhr.open(
      "POST",
      "/api/" +
        (file ? "upload" : "download") +
        "?" +
        new URLSearchParams({ name, version, path: path.value }),
    );
    xhr.setRequestHeader("X-F50", "1");
    xhr.responseType = "blob";
    xhr.timeout = 180000;
    const meter = file ? xhr.upload : xhr;
    meter.onprogress = (e) => {
      task.value = {
        ...t,
        progress: e.total ? Math.round((e.loaded / e.total) * 100) : 0,
        speed: (e.loaded * 1000) / Math.max(1, performance.now() - start),
        status: file && e.loaded === e.total ? "等待 MTP 写入" : "传输中",
      };
    };
    try {
      await new Promise<void>((resolve, reject) => {
        xhr.onload = async () => {
          if (xhr.status !== 200 && xhr.status !== 204) {
            reject(Error((await xhr.response?.text()) || "传输失败"));
            return;
          }
          if (!file) {
            const a = document.createElement("a");
            a.href = URL.createObjectURL(xhr.response);
            a.download = name;
            a.click();
            setTimeout(() => URL.revokeObjectURL(a.href), 30000);
          }
          resolve();
        };
        xhr.onerror = () => reject(Error("传输中断，请核实设备文件"));
        xhr.onabort = () => reject(Error("已取消，请刷新核实设备状态"));
        xhr.ontimeout = () => reject(Error("传输超时"));
        xhr.send(file ?? null);
      });
      task.value!.status = "已完成";
      task.value!.progress = 100;
    } catch (e) {
      task.value!.status = (e as Error).message;
      throw e;
    } finally {
      request = undefined;
    }
    await refresh();
  });
}
const native = computed(() => {
  const url = new URL("/index.html", location.href);
  url.protocol = "http:";
  if (state.value?.nativeHost) url.hostname = state.value.nativeHost;
  url.port = "8088";
  return url;
});
const sms = computed(() => {
  const url = state.value?.smsEntry
    ? new URL("/index.html", location.href)
    : new URL(native.value.href);
  if (state.value?.smsEntry) url.port = "8091";
  url.hash = "smslist";
  return url.href;
});
</script>
<template>
  <div class="shell" :class="{ dark }">
    <p v-if="signingIn">正在验证路由器登录状态…</p>
    <form v-else-if="!state" @submit.prevent="run(login)">
      <div class="brand">
        <span><Router /></span> F50 Manager
      </div>
      <h2>登录设备管理台</h2>
      <label
        >管理密码<input
          type="password"
          autocomplete="current-password"
          required
          v-model="password"
          placeholder="请输入管理密码"
      /></label>
      <p v-if="error" class="error">{{ error }}</p>
      <button class="primary" :disabled="busy">登录 <ArrowRight /></button>
    </form>
    <template v-else>
      <aside>
        <div class="brand">
          <span><Router /></span> F50 Manager
        </div>
        <nav>
          <button
            v-for="(title, i) in nav"
            :key="i"
            :class="{ active: page === i }"
            @click="page = i"
          >
            <component
              :is="[LayoutDashboard, FolderOpen, ArrowLeftRight][i]"
            />{{ title }}
          </button>
        </nav>
        <a :href="sms" target="_blank" rel="noreferrer"
          ><MessageSquare />原生短信后台 <ExternalLink
        /></a>
        <div class="foot"><Usb /> USB · MTP <small>v0.2.0</small></div>
      </aside>
      <main>
        <header>
          <h1>{{ nav[page] }}</h1>
          <small v-if="state.mock">模拟模式</small>
          <div class="grow"></div>
          <button title="刷新" :disabled="busy" @click="run(refresh)">
            <RefreshCw :class="{ spin: busy }" />
          </button>
          <button title="切换主题" @click="theme">
            <Sun v-if="dark" /><Moon v-else />
          </button>
          <button
            title="退出登录"
            :disabled="busy"
            @click="
              run(async () => {
                await api('logout');
                clear();
              })
            "
          >
            <LogOut />
          </button>
        </header>
        <p class="error" v-if="error">{{ error }}</p>
        <section v-if="page === 0">
          <article class="hero">
            <div>
              <div class="row">
                <span class="badge" :class="{ off: !state.online }"
                  >●　{{ state.online ? "设备在线" : "MTP 离线" }}</span
                >
              </div>
              <h2>ZTE F50 <b>5G</b></h2>
              <p>
                {{ state.device.Port || "等待 USB 连接" }}　·　{{
                  state.device.Speed
                    ? state.device.Speed + " Mbps"
                    : "自动检测中"
                }}
              </p>
              <a :href="native.href" target="_blank" rel="noreferrer"
                >打开原生后台 <ExternalLink
              /></a>
            </div>
            <Modem />
          </article>
          <h3>存储空间</h3>
          <div class="grid">
            <article
              v-for="(v, i) in drives"
              :key="v.Root"
              class="volume"
              :class="{ secondary: i % 2 }"
              @click="open(v.Root)"
            >
              <div class="row">
                <span class="icon"
                  ><HardDrive v-if="!i" /><Smartphone v-else
                /></span>
                <div>
                  <strong>{{ v.Label }}</strong><small>{{ v.Root }}</small>
                </div>
                <div class="grow"></div>
                <button title="浏览文件"><ChevronRight /></button>
              </div>
              <div class="row amount">
                <b>{{ size(v.Total - v.Free) }}</b> / {{ size(v.Total) }}
                <div class="grow"></div>
                {{ Math.round((1 - v.Free / v.Total) * 100) }}%
              </div>
              <progress :value="v.Total - v.Free" :max="v.Total" /><small
                >可用 {{ size(v.Free) }}</small
              >
            </article>
          </div>
          <article v-if="!drives.length">
            暂无可用存储，连接后将自动重试
          </article>
          <h3>系统资源</h3>
          <article v-if="m" class="stats">
            <div>
              <small><Cpu />运行平台</small><strong>{{ m.platform }}</strong
              ><small>{{ m.cores }} 核 · 1 分钟负载 {{ m.load ?? "—" }}</small>
            </div>
            <div>
              <small><Activity />服务内存</small
              ><strong>{{ size(m.VmRSS || m.heap) }}</strong
              ><small
                >{{ m.VmRSS ? "进程 RSS" : "Go 堆分配" }}
                {{
                  m.MemAvailable ? " · 可用 " + size(m.MemAvailable) : ""
                }}</small
              >
            </div>
            <div>
              <small><Clock />服务运行时间</small
              ><strong>{{ time(m.uptime) }}</strong
              ><small>每 30 秒刷新</small>
            </div>
          </article>
        </section>
        <section v-if="page === 1">
          <div class="row wrap">
            <button
              v-for="v in drives"
              :class="{ active: path.startsWith(v.Root) }"
              @click="open(v.Root)"
            >
              <HardDrive />{{ v.Label }}
            </button>
          </div>
          <article v-if="path" class="files">
            <div class="row wrap">
              <button
                v-for="(s, i) in path.slice(1).split('/')"
                @click="
                  open(
                    path
                      .split('/')
                      .slice(0, i + 2)
                      .join('/'),
                  )
                "
              >
                {{ s }} <ChevronRight />
              </button>
            </div>
            <div class="row wrap tools">
              <input v-model="search" placeholder="搜索当前目录" />
              <div class="grow"></div>
              <template v-if="write"
                ><button @click="mkdir()" :disabled="busy">
                  <FolderPlus />新建文件夹
                </button>
                <button
                  class="primary"
                  @click="input?.click()"
                  :disabled="busy"
                >
                  <Upload />上传文件</button
                ><input ref="input" type="file" hidden @change="pick"
              /></template>
              <button
                v-else-if="
                  !state.readonly &&
                  path.split('/').length === 2 &&
                  !items.some((f) => f.Name === 'F50-Manager')
                "
                @click="mkdir(true)"
                :disabled="busy"
              >
                创建 F50-Manager
              </button>
            </div>
            <small
              >{{
                state.readonly
                  ? "只读测试模式"
                  : write
                    ? "可写"
                    : "只读 · 请进入 F50-Manager 目录写入"
              }}
              · 上传和下载仅支持带扩展名的文件，最大 {{ size(state.limit) }} ·
              删除{{ state.deletion ? "已启用" : "已关闭" }}</small
            >
            <div class="row line" v-for="f in visible" :key="f.Version">
              <button
                class="filename"
                :disabled="
                  busy ||
                  (!f.Dir &&
                    (f.Size < 0 ||
                      f.Size > state.limit ||
                      !f.Name.includes('.')))
                "
                @click="
                  f.Dir
                    ? open(path + '/' + f.Name)
                    : transfer(f.Name, undefined, f.Version)
                "
              >
                <Folder v-if="f.Dir" class="folder" /><FileText v-else />{{
                  f.Name
                }}
              </button>
              <small>{{ f.Dir ? "文件夹" : size(f.Size) }}</small>
              <button
                title="下载"
                v-if="!f.Dir"
                :disabled="
                  busy ||
                  f.Size < 0 ||
                  f.Size > state.limit ||
                  !f.Name.includes('.')
                "
                @click="transfer(f.Name, undefined, f.Version)"
              >
                <Download />
              </button>
              <button
                title="删除"
                v-if="write && state.deletion && !f.Dir"
                :disabled="busy"
                @click="remove(f)"
              >
                <Trash2 />
              </button>
            </div>
            <p v-if="!visible.length">没有匹配的文件或文件夹</p>
          </article>
          <article v-else>请选择上方存储空间</article>
        </section>
        <article v-if="task" class="task">
          <div class="row wrap">
            <strong>{{ task.action }} · {{ task.name }}</strong>
            <div class="grow"></div>
            {{ task.progress }}% · {{ size(task.speed) }}/s
            <button v-if="busy && request" @click="request.abort()">
              取消
            </button>
          </div>
          <progress :value="task.progress" max="100" /><small
            >{{ task.status }} · 浏览器传输速度</small
          >
        </article>
        <article v-else-if="page === 2">
          暂无传输任务，本页显示本次会话最近一次传输。
        </article>
        <a
          class="mobile"
          :href="state?.smsEntry ? sms : native.href.replace('index.html', 'mobile.html')"
          target="_blank"
          rel="noreferrer"
          >原生短信后台 <ExternalLink
        /></a></main
    ></template>
  </div>
</template>
