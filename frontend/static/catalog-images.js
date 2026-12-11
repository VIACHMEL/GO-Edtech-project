// Keep source text selectable and diagrams in place. Never open an image viewer.
(() => {
    const root=document.querySelector(".catalog-workspace");
    if(!root)return;
    const prepared=new WeakSet();
    function failure(img) {
        if(!img.matches(".task-condition img"))return;
        const note=document.createElement("span");note.className="catalog-img-missing";
        const alt=img.alt?.trim();
        note.textContent="Не удалось загрузить изображение"+(alt?" · "+alt:"");img.replaceWith(note);
    }
    function prepare(scope){
        const owner=scope.closest?.(".task-condition");
        const nodes=owner?[owner]:scope.querySelectorAll?.(".task-condition")||[];
        for(const condition of nodes){
            const imgs=[...condition.querySelectorAll("img")];
            if(!imgs.some(i=>!prepared.has(i)))continue;
            for(const img of imgs){prepared.add(img);if(!img.complete&&!img.hasAttribute("width"))img.classList.add("catalog-img-pending");}
            condition.querySelector(".catalog-source-text")?.remove();
            const texts=[...new Set(imgs.filter(i=>i.classList.contains("task-formula")).map(i=>i.alt.trim())
                .filter(s=>s && !/^(?:Формула из условия|Иллюстрация к заданию|pic|image|формула|рисунок)(?:\s*\d+)?$/i.test(s) && !/\.(?:jpe?g|gif|webp|png)$/i.test(s)))];
            if(texts.length){
                const disclosure=document.createElement("details");disclosure.className="catalog-source-text";
                const label=document.createElement("summary");label.textContent="Текст к формулам из источника";disclosure.append(label);
                for(const text of texts){const line=document.createElement("p");line.textContent=text;disclosure.append(line);}
                condition.append(disclosure);
            }
            for(const img of imgs){if(img.complete&&!img.naturalWidth)failure(img);}
        }
    }
    root.addEventListener("error",event=>{if(event.target instanceof HTMLImageElement)failure(event.target);},true);
    root.addEventListener("load",e=>{if(e.target instanceof HTMLImageElement)e.target.classList.remove("catalog-img-pending");},true);
    prepare(root);
    new MutationObserver(records=>{for(const r of records){for(const node of r.addedNodes)if(node.nodeType===1)prepare(node);}}).observe(root,{childList:true,subtree:true});
})();
