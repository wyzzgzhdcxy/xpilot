<template>
  <div>
    <section class="panel">
      <div class="panel-head">
        <h2>两级分流</h2>
        <span class="panel-meta">浏览器 PAC 先判，xray 路由后判</span>
      </div>
      <div class="flowline">
        <span class="flow-node">浏览器请求</span>
        <span class="flow-arrow">→</span>
        <span class="flow-node accent">PAC 判定</span>
        <span class="flow-arrow">→</span>
        <span class="flow-node ok">DIRECT 直连</span>
        <span class="flow-or">或</span>
        <span class="flow-node">PROXY :10808</span>
        <span class="flow-arrow">→</span>
        <span class="flow-node accent">xray 路由</span>
        <span class="flow-arrow">→</span>
        <span class="flow-node ok">国内 / 内网直连</span>
        <span class="flow-node">其余走当前节点</span>
      </div>
      <p class="hint">任何一层判为直连，流量都不会经过节点。</p>
    </section>

    <section class="panel">
      <div class="panel-head">
        <h2>PAC 路由</h2>
        <span class="panel-meta">浏览器侧 · 先执行</span>
      </div>
      <div class="kv">
        <span class="kv-k">当前 PAC</span>
        <code>{{ state.pacURL || '—' }}</code>
      </div>
      <template v-if="state.lanPacURLs.length">
        <div class="kv">
          <span class="kv-k">局域网 PAC</span>
          <code>{{ state.lanPacURLs.join('    ') }}</code>
        </div>
        <p class="hint">手机 Wi-Fi → 配置代理 → 自动（PAC），填入上面的地址。</p>
      </template>
      <details class="more">
        <summary>规则与说明</summary>
        <p>浏览器访问每个网址前都会先执行 PAC 脚本，对每个请求返回两种结果之一：</p>
        <table>
          <tr><td class="k">DIRECT</td><td>浏览器直连目标网站，流量完全不经过 xpilot / xray</td></tr>
          <tr><td class="k">PROXY 127.0.0.1:10808</td><td>交给本地 xray，再由下面的 xray 路由做二次分流</td></tr>
        </table>
        <ul>
          <li>PAC 内容来自用户数据目录（%AppData%\xpilot）下的 <code>html/pac</code> 文件，由你自行维护（标准 FindProxyForURL 语法），xpilot 不生成它的内容，只负责通过 <code>http://127.0.0.1:6001/pac</code> 提供给系统；</li>
          <li>修改 html/pac 后点标题栏的“刷新 PAC”：xpilot 给 PAC 地址追加新的随机参数写回注册表并广播系统刷新，浏览器检测到 URL 变化会立即重新拉取规则；不手动刷新的话，最迟下一轮选点也会自动生效；</li>
          <li>“打开注册表”按钮可直接定位到系统代理所在的注册表项（Internet Settings）。</li>
        </ul>
        <p class="hint">PAC 文件内容请在「PAC 规则」页面查看与编辑。</p>
      </details>
    </section>

    <section class="panel">
      <div class="panel-head">
        <h2>xray 路由</h2>
        <span class="panel-meta">本地代理 127.0.0.1:10808 · 后执行</span>
      </div>
      <div class="route-summary">
        <span class="chip">入站 mixed :10808</span>
        <span class="chip">出站 proxy</span>
        <span class="chip">direct</span>
        <span class="chip">block</span>
        <span class="chip">domainStrategy AsIs</span>
      </div>
      <details class="more">
        <summary>分流规则与说明</summary>
        <p>只有被 PAC 交给 10808 端口的流量才会进入 xray，按下面的规则二次分流。规则由 xpilot 生成配置时写死，每次选点落地都会重建，改路由需要改代码（buildXrayConfig）。</p>
        <p><b>入站</b>：mixed 混合协议监听 127.0.0.1:10808（socks5 与 http 同端口，允许 UDP），开启流量嗅探（http/tls/quic）——从 TLS SNI、HTTP Host 还原真实目标域名，域名规则按嗅探结果匹配。</p>
        <p><b>出站</b>：共 3 个——proxy（当前选中的 vless 节点，第一个出站）、direct（freedom，本机直接连出）、block（blackhole 黑洞，已预置但当前没有规则引用）。</p>
        <p><b>域名策略 domainStrategy = AsIs</b>：路由只按域名规则匹配，不做本地 DNS 解析。不用 IPIfNonMatch 的原因：它需要先解析域名再匹配 IP 规则，而国内 ISP 的 DNS 会对被墙域名返回污染地址（例如谷歌的 203.208.x.x），这些假 IP 在 geoip 库里属于中国，国外站点会被“国内 IP → 直连”规则误判而打不开；AsIs 下未命中域名规则的域名把域名原样交给出站、由节点服务器负责解析，既不误判也更快。</p>
        <table class="route-tbl">
          <thead><tr><th>顺序</th><th>匹配条件</th><th>走向</th><th>说明</th></tr></thead>
          <tbody>
            <tr><td>1</td><td>目标 IP ∈ geoip:private</td><td class="o o-direct">direct</td><td>127.0.0.1、192.168.x.x、10.x.x.x 等本机/内网地址</td></tr>
            <tr><td>2</td><td>目标域名 ∈ geosite:cn</td><td class="o o-direct">direct</td><td>国内域名库（baidu.com、qq.com、12306.cn 等）</td></tr>
            <tr><td>3</td><td>目标 IP ∈ geoip:cn</td><td class="o o-direct">direct</td><td>国内 IP 段，主要命中纯 IP 访问的目标</td></tr>
            <tr><td>4</td><td>其余全部流量</td><td class="o o-proxy">proxy</td><td>未命中上述规则的走第一个出站，即当前节点</td></tr>
          </tbody>
        </table>
        <p>规则自上而下匹配，命中即停；geoip.dat / geosite.dat 随 exe 内嵌、释放到用户数据目录的 html\ 文件夹加载。</p>
        <p class="hint">核对走向：logs/xpilot-access.log 逐请求记录每个连接实际命中了哪个出站（proxy / direct）。<br />另外两点：选点阶段临时拉起的实测实例不带上述路由，全部流量直接走被测节点（测速口径一致，也省去 geoip/geosite 加载开销）；节点热替换只替换 proxy 出站，路由规则保持不变。</p>
      </details>
    </section>
  </div>
</template>

<script setup>
import { state } from '../store'
</script>
