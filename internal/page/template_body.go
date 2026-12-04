package page

const pageHTMLBody = `<body>
  <div class="shell">
    <header class="hero">
      <div>
        <h1>敏感对话数据保留策略模拟器</h1>
        <p>按租户、用户和功能预览提示词、附件与派生摘要的删除时间、恢复窗口和硬清除范围。当前数据来自本地确定性 mock，不包含真实敏感内容。</p>
        <div class="hero-meta">
          <span>策略修订 R{{.PolicyRevision}}</span>
          {{if .PolicyReason}}<span>当前变更：{{.PolicyReason}}</span>{{end}}
          <span>模拟时点 {{.AsOf}}</span>
          <span>生成于 {{.GeneratedAt}}</span>
        </div>
      </div>
      <button class="print" type="button" onclick="window.print()">打印 / 导出 PDF</button>
    </header>

    <div class="notice">
      <strong>不可逆边界：</strong>“待删除 · 可恢复”处于恢复窗口内；“待硬清除”已超过恢复窗口。任何已经执行清除的对象都会进入不可变清除账本，即使策略回滚或模拟重算，也不会重新出现。
    </div>

    <div class="stats">
      <div class="stat"><strong>{{.Summary.Total}}</strong><span>对象总数</span></div>
      <div class="stat"><strong>{{.Summary.Active}}</strong><span>生效中</span></div>
      <div class="stat"><strong>{{.Summary.PendingDelete}}</strong><span>待删除 · 可恢复</span></div>
      <div class="stat"><strong>{{.Summary.PurgeDue}}</strong><span>待硬清除</span></div>
      <div class="stat"><strong>{{.Summary.Purged}}</strong><span>已清除</span></div>
      <div class="stat"><strong>{{.Summary.Prompts}} / {{.Summary.Attachments}} / {{.Summary.Summaries}}</strong><span>提示词 / 附件 / 摘要</span></div>
    </div>

    <div class="toolbar">
      <label for="filter">筛选</label>
      <input id="filter" type="search" placeholder="输入对象 ID、标签、类型、状态或策略来源..." autocomplete="off">
    </div>

    <section class="card">
      <h2>策略矩阵</h2>
      <p>字段级继承顺序为 用户 &gt; 租户 &gt; 功能 &gt; 默认；“继承”表示由更宽作用域决定。恢复窗口从删除时点开始，到硬清除时点结束。</p>
      <div class="table-wrap">
        <table class="policy-table">
          <thead>
            <tr><th>作用域</th><th>对象</th><th>提示词留存</th><th>附件留存</th><th>摘要留存</th><th>恢复窗口</th></tr>
          </thead>
          <tbody>
            {{range .PolicyRows}}
            <tr data-scope="{{.Scope}}" data-search="{{.Scope}} {{.Key}} {{.Prompt}} {{.Attachment}} {{.Summary}} {{.Recovery}}">
              <td><span class="badge purged">{{.Scope}}</span></td>
              <td>{{.Key}}</td>
              <td>{{.Prompt}}</td>
              <td>{{.Attachment}}</td>
              <td>{{.Summary}}</td>
              <td>{{.Recovery}}</td>
            </tr>
            {{end}}
          </tbody>
        </table>
      </div>
    </section>

    <section class="card">
      <h2>策略修订历史</h2>
      <p>每次 apply 或 rollback 都会形成新修订；历史修订只用于策略回滚，不会清除不可变清除账本。</p>
      <div class="table-wrap">
        <table class="policy-table">
          <thead>
            <tr><th>修订</th><th>时间</th><th>变更原因</th></tr>
          </thead>
          <tbody>
            {{range .History}}
            <tr>
              <td>R{{.Revision}} {{if .Current}}<span class="badge active">当前</span>{{end}}</td>
              <td>{{.UpdatedAt}}</td>
              <td>{{.Reason}}</td>
            </tr>
            {{end}}
          </tbody>
        </table>
      </div>
    </section>

    <section class="card">
      <h2>按租户预览</h2>
      <p>同一租户下受用户级、租户级、功能级和默认策略共同影响的对象。</p>
      {{if .Tenants}}{{template "groupTable" .Tenants}}{{else}}<div class="empty">没有匹配对象。</div>{{end}}
    </section>

    <section class="card">
      <h2>按用户预览</h2>
      <p>用户级策略优先于租户、功能和默认策略；恢复窗口同样逐字段继承。</p>
      {{if .Users}}{{template "groupTable" .Users}}{{else}}<div class="empty">没有匹配对象。</div>{{end}}
    </section>

    <section class="card">
      <h2>按功能预览</h2>
      <p>功能级策略只覆盖未被子级作用域声明的字段，并跨租户生效。</p>
      {{if .Features}}{{template "groupTable" .Features}}{{else}}<div class="empty">没有匹配对象。</div>{{end}}
    </section>

    <footer>retention-sim · 仅使用 Go 1.24 标准库 · 策略与模拟状态保存在 JSON 文件中</footer>
  </div>
  <script>
    (function () {
      const input = document.getElementById("filter");
      const rows = Array.from(document.querySelectorAll("[data-search]"));
      const groups = Array.from(document.querySelectorAll(".group"));
      function applyFilter() {
        const query = input.value.trim().toLowerCase();
        rows.forEach(function (row) {
          const haystack = (row.getAttribute("data-search") || "").toLowerCase();
          row.style.display = query === "" || haystack.indexOf(query) !== -1 ? "" : "none";
        });
        groups.forEach(function (group) {
          const visible = Array.from(group.querySelectorAll(".filter-row")).some(function (row) {
            return row.style.display !== "none";
          });
          group.style.display = visible ? "" : "none";
        });
      }
      input.addEventListener("input", applyFilter);
    }());
  </script>
</body>
</html>

{{define "groupTable"}}
  {{range .}}
  <article class="group">
    <header class="group-head">
      <h3>{{.Key}}</h3>
      <span>{{.Counts.Total}} 项 · 提示词 {{.Counts.Prompts}} · 附件 {{.Counts.Attachments}} · 摘要 {{.Counts.Summaries}} · 待清除 {{.Counts.PurgeDue}}</span>
    </header>
    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>对象</th><th>类型</th><th>创建时间</th><th>删除时间</th>
            <th>可恢复到</th><th>硬清除</th><th>留存 / 恢复</th><th>状态</th><th>策略来源</th>
          </tr>
        </thead>
        <tbody>
          {{range .Rows}}
          <tr class="filter-row" data-search="{{.ID}} {{.Label}} {{.Kind}} {{.Status}} {{.RetentionSource}} {{.RecoverySource}}">
            <td><span class="id">{{.ID}}</span><span class="label">{{.Label}}</span></td>
            <td>{{.Kind}}</td>
            <td>{{.CreatedAt}}</td>
            <td>{{.DeleteAt}}</td>
            <td>{{.RecoverableUntil}}</td>
            <td>{{.PurgeAt}}</td>
            <td>{{.Retention}} / {{.Recovery}}</td>
            <td>
              <span class="badge {{.StatusClass}}">{{.Status}}</span>
              {{if .PurgedAt}}<span class="label">清除于 {{.PurgedAt}} · R{{.PurgedPolicy}}</span>{{end}}
            </td>
            <td><span class="source">{{.RetentionSource}}<br>{{.RecoverySource}}</span></td>
          </tr>
          {{end}}
        </tbody>
      </table>
    </div>
  </article>
  {{end}}
{{end}}
`
