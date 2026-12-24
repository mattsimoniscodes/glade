trigger L2ChAfterRun on L2ChAfter__c (after delete, after undelete, after update) {
    L2Ch.seen((Trigger.isBefore ? 'B' : 'A') + (Trigger.isInsert ? 'I' : Trigger.isUpdate ? 'U' : Trigger.isDelete ? 'D' : 'N'), Trigger.isDelete ? Trigger.old : Trigger.new, Trigger.size);
}
