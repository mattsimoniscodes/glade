public class L2Cn {
    static Boolean off = true;
    static List<String> log = new List<String>();
    public static void grant() { User me = new User(Id = UserInfo.getUserId()); System.runAs(me) { insert new PermissionSetAssignment(AssigneeId = me.Id, PermissionSetId = [SELECT Id FROM PermissionSet WHERE Name = 'L2Cn'].Id); } }
    public static void run(String kind, Boolean isBefore, String how, List<SObject> old, List<SObject> now) {
        if (off) return;
        List<SObject> l = how == 'D' ? old : now; String s = kind + (isBefore ? 'B' : 'A') + how;
        if (kind == 'P') { List<String> p = new List<String>(); for (Integer i = 0; i < l.size(); i++) p.add(l[i].get('Name') + ' ' + old[i].get('Sum__c') + '>' + now[i].get('Sum__c')); log.add(s + '(' + String.join(p, ', ') + ')'); return; }
        log.add(s + l.size());
        // What a later run leaves behind although everything is undone.
        Integer n = [SELECT COUNT() FROM L2CnL__c];
        if (!isBefore) try { Messaging.SingleEmailMessage m = new Messaging.SingleEmailMessage(); m.setToAddresses(new List<String>{'nobody@example.com'}); m.setSubject('s'); m.setPlainTextBody('b'); Messaging.sendEmail(new List<Messaging.SingleEmailMessage>{m}); } catch (Exception e) { log.add('no mail'); }
        for (SObject r : l) {
            String m = (String) r.get('Mode__c');
            if (m == (isBefore ? 'e' : 'a')) r.addError('no ' + r.get('Name'));
            if (m == (isBefore ? 't' : 'u')) throw new IllegalArgumentException('thrown ' + r.get('Name'));
        }
    }
    static String clean(String s) { return s.replaceAll('[a-zA-Z0-9]{15,18}', '<id>').replaceAll('\\s+', ' '); }
    // "<row>=<kind>;..." names the refused rows.
    public static void go(String op, Integer n, String refused, Boolean untyped) {
        System.runAs(new User(Id = UserInfo.getUserId())) {
            List<L2CnP__c> p = new List<L2CnP__c>{new L2CnP__c(Name = 'p0'), new L2CnP__c(Name = 'p1'), new L2CnP__c(Name = 'full', Max__c = 0)}; insert p;
            List<L2CnL__c> look = new List<L2CnL__c>{new L2CnL__c(Name = 'good', Note__c = 'ok'), new L2CnL__c(Name = 'bad')}; insert look;
            insert new L2CnC__c(Name = 'first', P__c = p[1].Id, Req__c = 'x', Uni__c = 'dup');
            Map<Integer, String> kinds = new Map<Integer, String>(); if (refused != '') for (String x : refused.split(';')) kinds.put(Integer.valueOf(x.substringBefore('=')), x.substringAfter('='));
            List<L2CnC__c> l = new List<L2CnC__c>(), stored = new List<L2CnC__c>();
            for (Integer i = 0; i < n; i++) {
                L2CnC__c r = new L2CnC__c(Name = 'c' + i, P__c = p[kinds.get(i) == 'p' && op != 'insert' ? 2 : 0].Id, Req__c = 'x', Amount__c = op == 'delete' || op == 'update' ? 0 : 1);
                l.add(r); if (op == 'update' || op == 'delete' || op == 'upsert' && Math.mod(i, 2) == 1) stored.add(r);
                if (op == 'delete' && kinds.containsKey(i) && kinds.get(i) != 'g') r.Mode__c = kinds.get(i);
                if (op == 'upsert' && Math.mod(i, 2) == 1) r.Amount__c = 0;
            }
            if (op != 'insert') insert stored;
            if (op != 'delete') for (Integer i = 0; i < n; i++) {
                L2CnC__c r = l[i]; String k = kinds.get(i); if (op != 'insert') r.Amount__c = 1;
                if (k == null) continue;
                if (k == 'r') r.Req__c = null; else if (k == 'l') r.Short__c = 'too long'; else if (k == 'd') r.Uni__c = 'dup'; else if (k == 'q') r.Uni__c = 'same'; else if (k == 'f') r.Look__c = look[1].Id; else if (k == 'p') { if (r.Id == null) r.P__c = p[2].Id; } else r.Mode__c = k;
            }
            if (op == 'delete') { List<L2CnC__c> gone = new List<L2CnC__c>(); for (Integer i : kinds.keySet()) if (kinds.get(i) == 'g') gone.add(new L2CnC__c(Id = l[i].Id)); if (!gone.isEmpty()) delete gone; }
            List<SObject> x = new List<SObject>(); x.addAll(l);
            Integer had = 0; for (SObject r : l) if (r.Id != null) had++;
            Integer q = Limits.getQueries(), dr = Limits.getDmlRows(), ds = Limits.getDmlStatements(), em = Limits.getEmailInvocations(); String result = 'saved'; off = false;
            try {
                if (op == 'insert') { if (untyped) insert x; else insert l; }
                if (op == 'update') { if (untyped) update x; else update l; }
                if (op == 'upsert') upsert l;
                if (op == 'delete') { if (untyped) delete x; else delete l; }
            } catch (DmlException e) {
                List<String> s = new List<String>(); for (Integer i = 0; i < e.getNumDml() && i < 5; i++) s.add(e.getDmlIndex(i) + ' ' + e.getDmlType(i) + ' ' + clean(e.getDmlMessage(i)).left(60));
                result = 'REFUSED ' + e.getNumDml() + ': ' + String.join(s, ' & ') + ' | ' + clean(e.getMessage()).left(200);
            }
            off = true;
            Integer have = 0; for (SObject r : l) if (r.Id != null) have++;
            System.assert(false, String.join(log, ' ') + '\n' + result + '\nqueries ' + (Limits.getQueries() - q) + ' statements ' + (Limits.getDmlStatements() - ds) + ' rows ' + (Limits.getDmlRows() - dr) + ' mails ' + (Limits.getEmailInvocations() - em) + '\nIds ' + had + '>' + have + ' stored ' + [SELECT COUNT() FROM L2CnC__c]);
        }
    }
}
