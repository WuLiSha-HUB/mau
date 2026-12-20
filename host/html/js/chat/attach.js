// ═══════════════════════════════════════════
// chat/attach.js —— 文件附件上传与待发区（侧翼件 · 2026-11-20 全类型文件）
//
// 链路：选文件 / 拖拽 / 粘贴（非图片）→ 逐个上传（POST /api/v1/chat-files，原始字节 + X-File-Name）
//      → 待发区回显（文件名 + 移除按钮）→ 发送时投递正文 + files 路径列表
//      （**编号与包裹由后端在落前文时刻组装**——前端零路径知识，与图片通道同约定）
// 边界：图片仍归 paste.js（image/* 通道）；本件只接非图片文件。
// 失败面：上传失败不入待发区（防死路径进包裹）+ 待发区尾部可见提示（3s 自动消失）。
// ═══════════════════════════════════════════

/// 待发文件顺序表：[{ path, name, size }]
var pendFiles = [];
/// 上传中计数——占位显示 + 发送时拒发（防漏文件）
var fileUploading = 0;

/// 图片判定——非图片才走本通道（图片归 paste.js）
function fileIsImage(file) {
    return !!(file && file.type && file.type.indexOf('image/') === 0);
}

/// 逐文件上传——成功后入待发区；失败给可见提示且不入列（防死路径进包裹）
function fileUpload(file) {
    if (!file) { return; }
    fileUploading = fileUploading + 1;
    fileRender();
    fetch('/api/v1/chat-files', {
        method: 'POST',
        headers: {
            'Content-Type': (file.type || 'application/octet-stream'),
            // HTTP 头只允许 ASCII——原名 URL 编码后传；宿主解码后落盘
            'X-File-Name': encodeURIComponent(file.name || 'file')
        },
        body: file
    })
        .then(function (r) {
            return r.json();
        })
        .then(function (d) {
            fileUploading = fileUploading - 1;
            if (!d || !d.ok || !d.path) {
                fileRender();
                fileNotice((d && d.error) ? d.error : '文件上传失败');
                return;
            }
            pendFiles.push({ path: d.path, name: d.name || (file.name || 'file'), size: file.size || 0 });
            fileRender();
        })
        .catch(function (err) {
            fileUploading = fileUploading - 1;
            fileRender();
            fileNotice('文件上传失败: ' + err);
        });
}

/// 失败可见化——待发区尾部提示（3 秒自动消失；不阻断）
function fileNotice(msg) {
    var box = document.getElementById('chatFiles');
    if (!box) { return; }
    var d = document.createElement('span');
    d.className = 'chat-file-err';
    d.textContent = msg;
    box.appendChild(d);
    setTimeout(function () {
        if (d.parentNode) { d.parentNode.removeChild(d); }
    }, 3000);
}

/// 待发区渲染——文件条 + 移除按钮 + 上传中占位
function fileRender() {
    var box = document.getElementById('chatFiles');
    if (!box) { return; }
    box.textContent = '';
    for (var i = 0; i < pendFiles.length; i = i + 1) {
        box.appendChild(filePendingItem(pendFiles[i], i));
    }
    for (var k = 0; k < fileUploading; k = k + 1) {
        var w = document.createElement('span');
        w.className = 'chat-file-loading';
        w.textContent = '上传中…';
        box.appendChild(w);
    }
}

/// 待发项——图标 + 文件名（截断）+ 移除按钮
function filePendingItem(item, index) {
    var box = document.createElement('span');
    box.className = 'chat-file';
    var name = document.createElement('span');
    name.className = 'chat-file-name';
    name.title = item.path;
    name.textContent = '📄 ' + item.name;
    var del = document.createElement('button');
    del.type = 'button';
    del.className = 'chat-file-del';
    del.title = '移除这个文件（不发送）';
    del.textContent = '×';
    del.addEventListener('click', function () {
        fileRemove(index);
    });
    box.appendChild(name);
    box.appendChild(del);
    return box;
}

/// 移除单个
function fileRemove(index) {
    if (index < 0 || index >= pendFiles.length) { return; }
    pendFiles.splice(index, 1);
    fileRender();
}

/// 清空待发区——发送后调用
function fileClear() {
    pendFiles = [];
    fileRender();
}

/// 路径列表——投递载荷（编号与包裹由后端组装）
function filePaths() {
    var out = [];
    for (var i = 0; i < pendFiles.length; i = i + 1) {
        out.push(pendFiles[i].path);
    }
    return out;
}

/// 上传中判据——发送面用（上传未完成不发，防漏文件）
function fileBusy() {
    return fileUploading > 0;
}

/// 粘贴分派——非图片文件走本通道（图片由 paste.js 处理；纯文本原样入框）
function attachOnPaste(e) {
    var dt = e.clipboardData;
    if (!dt) { return; }
    var files = [];
    var items = dt.items || [];
    for (var i = 0; i < items.length; i = i + 1) {
        if (items[i].kind === 'file' && items[i].type && items[i].type.indexOf('image/') !== 0) {
            var f = items[i].getAsFile();
            if (f) { files.push(f); }
        }
    }
    if (files.length === 0) { return; }
    e.preventDefault();
    for (var k = 0; k < files.length; k = k + 1) {
        fileUpload(files[k]);
    }
}

/// 拖拽分派——图片归 paste.js 的 pendUpload，其余归本件
function attachOnDrop(e) {
    var files = e.dataTransfer && e.dataTransfer.files;
    if (!files || files.length === 0) { return; }
    e.preventDefault();
    for (var i = 0; i < files.length; i = i + 1) {
        if (fileIsImage(files[i])) {
            if (typeof pendUpload === 'function') { pendUpload(files[i]); }
        } else {
            fileUpload(files[i]);
        }
    }
}

/// 接线——按钮 / 选择框 / 输入区粘贴 / 输入区拖拽（本件加载于页面尾部，DOM 已就绪）
function attachInit() {
    var btn = document.getElementById('chatFileBtn');
    var input = document.getElementById('chatFileInput');
    if (btn && input) {
        btn.addEventListener('click', function () {
            input.value = '';
            input.click();
        });
        input.addEventListener('change', function () {
            var files = input.files || [];
            for (var i = 0; i < files.length; i = i + 1) {
                if (fileIsImage(files[i])) {
                    if (typeof pendUpload === 'function') { pendUpload(files[i]); }
                } else {
                    fileUpload(files[i]);
                }
            }
            input.value = '';
        });
    }
    var box = document.getElementById('chatSendInput');
    if (box) {
        box.addEventListener('paste', attachOnPaste);
    }
    var zone = document.getElementById('chatbar');
    if (zone) {
        zone.addEventListener('dragover', function (e) {
            e.preventDefault();
        });
        zone.addEventListener('drop', attachOnDrop);
    }
}

attachInit();
