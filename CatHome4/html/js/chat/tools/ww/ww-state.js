// ═══════════════════════════════════════════
// chat/tools/ww/ww-state.js —— ww-state / 牌面读取（WwCat · A422）
// 声明：输入无参意图行 + 折叠行读阶段与轮次 + 输出逐字段摊平（阶段 / 我是谁 / 存活 / 可做 / 私有）。
//       段结构归骨架 `json`（本件把视图摊成人类可读行；解析不出走骨架原文，不静默）。
// 回执形态（GameStateView · 本体 GET /api/v1/state 按视角裁剪）：
//       {gameId, phase, turn, speechRound, speechRounds, me{displayName,role,isAlive},
//        alivePlayers[{displayName}], speechPartial?, legalActions[{action,targetNames[],textMaxLength?,hint?}],
//        privateKnowledge?{teammateNames?,seerResults?[{targetName,isWerewolf}],witchPotions?,tonightVictimName?}}
// 失败态：ERR|WW_<code>|message（可能第二行「当前牌面：{…}」）——本件不接管，走骨架原文。
// 本件同时持 ww 组的中文名映射（阶段 / 角色 / 动作）——ww-act 件按组内加载顺序引用，缺失自查回落原始值。
// ═══════════════════════════════════════════

// ── 中文名映射（ww 组共用——阶段 / 角色 / 动作）────────────────
var WW_PHASE_LABELS = {
    'init': '准备',
    'intro': '自我介绍',
    'night': '夜晚',
    'dawn': '天亮',
    'daySpeech': '白天发言',
    'dayVote': '投票',
    'exile': '放逐',
    'gameOver': '结束'
};

var WW_ROLE_LABELS = {
    'villager': '村民',
    'werewolf': '狼人',
    'seer': '预言家',
    'witch': '女巫',
    'hunter': '猎人',
    'guard': '守卫'
};

var WW_ACTION_LABELS = {
    'speak': '发言',
    'vote': '投票',
    'abstain': '弃票',
    'lastWords': '遗言',
    'wolfChat': '狼队讨论',
    'wolfKill': '刀人',
    'seerCheck': '查验',
    'witchSave': '救人',
    'witchPoison': '毒人',
    'witchNone': '不用药',
    'guard': '守护',
    'shoot': '开枪'
};

/// 阶段名——未登记原值直显（不猜、不吞）
function wwPhaseName(v) {
    var t = (typeof v === 'string') ? v : '';
    var label = WW_PHASE_LABELS[t];
    return (typeof label === 'string') ? label : t;
}

/// 角色名——未登记原值直显
function wwRoleName(v) {
    var t = (typeof v === 'string') ? v : '';
    var label = WW_ROLE_LABELS[t];
    return (typeof label === 'string') ? label : t;
}

/// 动作名——「发言（speak）」形态；未登记原值直显
function wwActionName(v) {
    var t = (typeof v === 'string') ? v : '';
    var label = WW_ACTION_LABELS[t];
    return (typeof label === 'string') ? (label + '（' + t + '）') : t;
}

/// 名字数组 → 「a / b / c」；空数组返回空态文本
function wwNameList(v, emptyText) {
    if (!Array.isArray(v) || v.length === 0) {
        return emptyText;
    }
    var names = [];
    for (var i = 0; i < v.length; i = i + 1) {
        var name = (v[i] && typeof v[i].displayName === 'string') ? v[i].displayName : '';
        if (name.length > 0) {
            names.push(name);
        }
    }
    return (names.length > 0) ? names.join(' / ') : emptyText;
}

/// 原告字符串数组 → 「a / b / c」；空返回空态文本
function wwRawList(v, emptyText) {
    if (!Array.isArray(v) || v.length === 0) {
        return emptyText;
    }
    return v.join(' / ');
}

/// 可做动作行——每条动作一行（动作名 + 目标域 / 字数域 / 提示）
function wwLegalLines(list) {
    if (!Array.isArray(list) || list.length === 0) {
        return ['可做     （只能等——本环节没有可执行动作）'];
    }
    var out = [];
    for (var i = 0; i < list.length; i = i + 1) {
        var item = list[i];
        if (!item || typeof item !== 'object') {
            continue;
        }
        var line = wwActionName(item.action);
        var targets = (Array.isArray(item.targetNames) && item.targetNames.length > 0) ? item.targetNames.join(' / ') : '';
        if (targets.length > 0) {
            line = line + ' → ' + targets;
        }
        if (typeof item.textMaxLength === 'number' && item.textMaxLength > 0) {
            line = line + '（正文 ≤' + item.textMaxLength + ' 字）';
        }
        if (typeof item.hint === 'string' && item.hint.length > 0) {
            line = line + ' ｜ ' + item.hint;
        }
        out.push('可做     ' + line);
    }
    return (out.length > 0) ? out : ['可做     （只能等——本环节没有可执行动作）'];
}

/// 私有知识行——队友 / 验人 / 药水 / 今晚倒牌（不适用字段为空，不出该段）
function wwPrivateLines(pk) {
    if (!pk || typeof pk !== 'object') {
        return [];
    }
    var parts = [];
    var mates = wwRawList(pk.teammateNames, '');
    if (mates.length > 0) {
        parts.push('狼队友 ' + mates);
    }
    if (Array.isArray(pk.seerResults) && pk.seerResults.length > 0) {
        var results = [];
        for (var i = 0; i < pk.seerResults.length; i = i + 1) {
            var item = pk.seerResults[i];
            if (!item || typeof item !== 'object') {
                continue;
            }
            var who = (typeof item.targetName === 'string') ? item.targetName : '';
            if (who.length === 0) {
                continue;
            }
            results.push(who + '=' + ((item.isWerewolf === true) ? '狼人' : '好人'));
        }
        if (results.length > 0) {
            parts.push('验人 ' + results.join(' / '));
        }
    }
    if (typeof pk.witchPotions === 'string' && pk.witchPotions.length > 0) {
        parts.push('药水 ' + pk.witchPotions);
    }
    if (typeof pk.tonightVictimName === 'string' && pk.tonightVictimName.length > 0) {
        parts.push('今晚倒牌 ' + pk.tonightVictimName);
    }
    return (parts.length > 0) ? ['私有     ' + parts.join(' ｜ ')] : [];
}

toolDecl('ww-state', {
    icon: '🐺',
    inputLines: function () {
        return [];
    },
    headline: function (a, r) {
        if (r === undefined) {
            return '牌面 · 处理中';
        }
        var o = ovJson(r);
        if (!o) {
            return '牌面' + ovStat(r);
        }
        var head = '牌面 · ' + ovText(wwPhaseName(o.phase)) + ' · 第 ' + ovMetaNum(o, 'turn', 0) + ' 轮';
        var me = (o.me && typeof o.me === 'object') ? o.me : null;
        if (me) {
            head = head + ' · ' + ovText(me.displayName);
        }
        return head;
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        var alive = Array.isArray(o.alivePlayers) ? o.alivePlayers.length : 0;
        return ' · 存活 ' + alive + ' 人';
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var out = [];
        var rounds = ovMetaNum(o, 'speechRounds', 0);
        var roundLine = '阶段    ' + ovText(wwPhaseName(o.phase)) + ' · 第 ' + ovMetaNum(o, 'turn', 0) + ' 轮';
        if (rounds > 0) {
            roundLine = roundLine + '（发言 ' + ovMetaNum(o, 'speechRound', 0) + '/' + rounds + '）';
        }
        out.push(roundLine);
        var me = (o.me && typeof o.me === 'object') ? o.me : null;
        if (me) {
            var selfLine = '我是    ' + ovText(me.displayName) + ' · ' + ovText(wwRoleName(me.role)) + ' · ' + ((me.isAlive === true) ? '存活' : '出局');
            out.push(selfLine);
        }
        var aliveText = wwNameList(o.alivePlayers, '（无）');
        var aliveCount = Array.isArray(o.alivePlayers) ? o.alivePlayers.length : 0;
        out.push('存活    ' + aliveCount + ' 人：' + aliveText);
        if (typeof o.speechPartial === 'string' && o.speechPartial.length > 0) {
            out.push('收集中  ' + ovPeek(o.speechPartial));
        }
        var legal = wwLegalLines(o.legalActions);
        for (var i = 0; i < legal.length; i = i + 1) {
            out.push(legal[i]);
        }
        var priv = wwPrivateLines(o.privateKnowledge);
        for (var j = 0; j < priv.length; j = j + 1) {
            out.push(priv[j]);
        }
        return out;
    }
});
