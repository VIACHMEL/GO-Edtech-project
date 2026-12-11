(() => {
    const form = document.getElementById("pick-form");
    const topics = JSON.parse(document.getElementById("pick-topic-data").textContent);
    const modes = form.querySelectorAll("[data-pick-mode]");
    const additions = form.querySelectorAll("[data-add-rule]");
    const submit = form.querySelector('button[type="submit"]');
    const hint = document.getElementById("pick-hint");
    const retry = document.getElementById("pick-retry");
    const selector = 'select[name="number"],select[name="level_number"]';
    const levels = ["base","advanced","high"];
    let rememberedLevels=null;
    let catalog=null, failed=false, lastMode=form.elements.mode.value;
    const available=()=>catalog?.filter(r=>r.subject===form.elements.subject.value && r.exam_type===form.elements.exam_type.value);
    function options() {
        const rows=available()||[];
        const ids=[...new Set(rows.map(r=>r.number))];
        for(const select of form.querySelectorAll(selector)){
            const saved=select.value||select.dataset.number;
            select.replaceChildren(new Option("Выберите номер",""),...ids.map(n=>
                new Option(["№ "+n,(topics[form.elements.subject.value+":"+form.elements.exam_type.value]||[])[n-1],"заданий: "+rows.filter(r=>r.number===n).reduce((a,r)=>a+r.count,0)].filter(Boolean).join(" · "),n)));
            select.value=ids.includes(Number(saved))?saved:"";
            delete select.dataset.number;
        }
    }
    function load(){
        failed=false;retry.hidden=true;sync();
        fetch("/teacher/bank/?facets=availability",{headers:{Accept:"application/json"}}).then(r=>r.ok?r.json():null).then(d=>{
            if(!Array.isArray(d?.numbers))throw new Error();catalog=d.numbers;options();sync();
        }).catch(()=>{failed=true;retry.hidden=false;sync()});
    }
    retry.addEventListener("click",load);
    function transfer(){
        const mode=form.elements.mode.value;
        if(lastMode===mode)return;
        const old=document.getElementById(lastMode==="common"?"pick-rules":"pick-level-rules");
        const dest=document.getElementById(mode==="common"?"pick-rules":"pick-level-rules");
        const signature=rows=>JSON.stringify([...rows.children].map(r=>[r.querySelector(selector).value,r.querySelector("[name=count]")?.value,form.elements.difficulty.value]));
        if(mode==="levels"&&rememberedLevels?.signature===signature(old)){dest.replaceChildren(...rememberedLevels.rows.map(r=>r.cloneNode(true)));lastMode=mode;return;}
        const copyWithValues=r=>{const c=r.cloneNode(true);const fields=[...r.querySelectorAll("input,select")];[...c.querySelectorAll("input,select")].forEach((el,i)=>{el.value=fields[i].value;if(el.tagName==="SELECT")for(const o of el.options)o.defaultSelected=o.selected;else el.defaultValue=el.value});return c};
        const previous=mode==="common"?[...old.children].map(copyWithValues):null;
        const template=dest.firstElementChild.cloneNode(true);
        const rows=[...old.children].map(src=>{
            const row=template.cloneNode(true); row.querySelector(selector).value=src.querySelector(selector).value;
            if(mode==="common"){
                row.querySelector('[name=count]').value=[...levels,"any_count"].reduce((a,k)=>a+(Number(src.querySelector('[name='+k+']').value)||0),0)||1;
            }else{
                const common=form.elements.difficulty.value;
                for(const k of [...levels,"any_count"]) row.querySelector('[name='+k+']').value=k===(levels.includes(common)?common:"any_count")?src.querySelector('[name=count]').value:0;
            }
            return row;
        });
        dest.replaceChildren(...rows);if(previous)rememberedLevels={signature:signature(dest),rows:previous};lastMode=mode;
    }
    function sync() {
        const mode = form.elements.mode.value;
        const totals = {base: 0, advanced: 0, high: 0, other: 0};
        const names = topics[form.elements.subject.value + ":" + form.elements.exam_type.value] || [];
        for (const section of modes) {
            const active = section.dataset.pickMode === mode;
            section.hidden = !active;
            section.disabled = !active;
            if (!active) continue;
            for (const row of section.querySelectorAll(".pick-row")) {
                const number = Number(row.querySelector(selector).value);
                const matching=(available()||[]).filter(r=>r.number===number);
                const code=mode==="common"?form.elements.difficulty.value:"";
                const count=matching.filter(r=>!code||r.difficulty===code).reduce((a,r)=>a+r.count,0);
                row.querySelector("[data-pick-topic]").textContent = number ? [names[number-1], "Доступно: "+count].filter(Boolean).join(" · ") : "";
                if (!number) continue;
                if (mode === "common") {
                    const level = form.elements.difficulty.value;
                    const key = Object.hasOwn(totals, level) ? level : "other";
                    totals[key] += row.querySelector('[name="count"]').valueAsNumber || 0;
                } else {
                    totals.other += Number(row.querySelector("[name=any_count]").value)||0;
                    for (const key of levels) {
                        totals[key] += row.querySelector('[name="' + key + '"]').valueAsNumber || 0;
                    }
                }
            }
        }
        for (const add of additions) {
            const rows = document.getElementById(add.dataset.addRule);
            add.hidden = false;
            add.disabled = rows.children.length >= 100;
            for (const button of rows.querySelectorAll("[data-remove-rule]")) {
                button.hidden = rows.children.length === 1;
            }
        }
        const total=Object.values(totals).reduce((a,b)=>a+b,0);
        const rows=available();
        submit.disabled=!rows?.length || !total || total>100;
        hint.textContent = failed ? "Не удалось получить номера из банка." : !rows ? "Загружаем доступные номера…" : !rows.length ? "В банке пока нет заданий для этого экзамена и предмета." : !total ? "Выберите номер и количество заданий." : total>100 ? "В варианте может быть не более 100 заданий." : "После подбора можно заменить отдельные задания.";
        form.querySelector("[data-pick-total]").textContent=total;
        form.querySelector("[data-pick-subject]").textContent = [form.elements.subject, form.elements.exam_type]
            .map(select => select.selectedOptions[0].textContent).join(" · ");
        for (const [key, count] of Object.entries(totals)) {
            form.querySelector('[data-pick-count="' + key + '"]').textContent = count;
        }
        form.querySelector("[data-pick-other]").hidden = totals.other === 0;
    }
    for (const add of additions) {
        add.addEventListener("click", () => {
            const rows = document.getElementById(add.dataset.addRule);
            const row = rows.firstElementChild.cloneNode(true);
            for (const input of row.querySelectorAll("input")) {
                input.value = input.name === "count" ? "1" : input.min === "0" ? "0" : "";
            }
            for (const select of row.querySelectorAll("select")) select.value = "";
            rows.append(row);
            sync();
            row.querySelector(selector).focus();
        });
    }
    form.addEventListener("click", event => {
        const remove = event.target.closest("[data-remove-rule]");
        if (!remove) return;
        const row = remove.closest(".pick-row");
        const rows = row.parentElement;
        if (rows.children.length === 1) return;
        row.remove();
        sync();
        form.querySelector('[data-add-rule="' + rows.id + '"]').focus();
    });
    form.addEventListener("input", event=>{
        if(event.target.name==="mode")transfer();
        if(["subject","exam_type"].includes(event.target.name))options();
        sync();
    });
    load();
    sync();
})();
