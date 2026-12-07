import type { TypeAndName } from './base.ts';

export enum ScheduledTransactionStatus {
    Active = 1,
    Disabled = 2,
    Expired = 3
}

export class TemplateType implements TypeAndName {
    private static readonly allInstances: TemplateType[] = [];
    private static readonly allInstancesByType: Record<number, TemplateType> = {};

    public static readonly Normal = new TemplateType(1, 'Normal');
    public static readonly Schedule = new TemplateType(2, 'Schedule');

    public readonly type: number;
    public readonly name: string;

    private constructor(type: number, name: string) {
        this.type = type;
        this.name = name;

        TemplateType.allInstances.push(this);
        TemplateType.allInstancesByType[type] = this;
    }

    public static values(): TemplateType[] {
        return TemplateType.allInstances;
    }

    public static valueOf(type: number): TemplateType | undefined {
        return TemplateType.allInstancesByType[type];
    }
}

export class ScheduledTemplateFrequencyType implements TypeAndName {
    private static readonly allInstances: ScheduledTemplateFrequencyType[] = [];
    private static readonly allInstancesByType: Record<number, ScheduledTemplateFrequencyType> = {};

    public static readonly Disabled = new ScheduledTemplateFrequencyType(0, 'Disabled');
    public static readonly Daily = new ScheduledTemplateFrequencyType(3, 'Daily');
    public static readonly EveryNDays = new ScheduledTemplateFrequencyType(5, 'Every N Days');
    public static readonly Weekly = new ScheduledTemplateFrequencyType(1, 'Weekly');
    public static readonly Monthly = new ScheduledTemplateFrequencyType(2, 'Monthly');
    public static readonly Yearly = new ScheduledTemplateFrequencyType(4, 'Yearly');
    public static readonly EveryNWeeks = new ScheduledTemplateFrequencyType(6, 'Every N Weeks');
    public static readonly EveryNMonths = new ScheduledTemplateFrequencyType(7, 'Every N Months');
    public static readonly EveryNYears = new ScheduledTemplateFrequencyType(8, 'Every N Years');

    public readonly type: number;
    public readonly name: string;

    private constructor(type: number, name: string) {
        this.type = type;
        this.name = name;

        ScheduledTemplateFrequencyType.allInstances.push(this);
        ScheduledTemplateFrequencyType.allInstancesByType[type] = this;
    }

    public static values(): ScheduledTemplateFrequencyType[] {
        return ScheduledTemplateFrequencyType.allInstances;
    }

    public static valueOf(type: number): ScheduledTemplateFrequencyType | undefined {
        return ScheduledTemplateFrequencyType.allInstancesByType[type];
    }

    // these types store N as the only frequency value, and repeat every N units counted from the scheduled start date
    public static isEveryNInterval(type: number): boolean {
        return type === ScheduledTemplateFrequencyType.EveryNDays.type
            || type === ScheduledTemplateFrequencyType.EveryNWeeks.type
            || type === ScheduledTemplateFrequencyType.EveryNMonths.type
            || type === ScheduledTemplateFrequencyType.EveryNYears.type;
    }
}
